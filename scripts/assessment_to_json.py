#!/usr/bin/env python3
"""Convert the «индивидуальные оценки» workbooks of an offline assessment into
the JSON that backend/cmd/assessimport loads.

    .tools/venv/bin/python -I scripts/assessment_to_json.py "<folder>" out.json

One workbook per department, one sheet per employee:

    A1  full name (a unit may follow in brackets: «… (ОИТ ГПП)»)
    A2  «Дата ассессмента: 14.04.2026» or a remark when there is no date
    A3  «МК: …»        the name as the competency matrix spells it
    A4  «Фиксация: …»  the name as the assessors' sheet spells it
    A5  optional remark
    header row («Компетенция» in column A), then one row per competency.

Header columns are either an assessor's name, or «<Рук …> — оценка» /
«<Рук …> — фидбэк» for a manager's mark and comment.

The script only reads and normalises: who the people are, which competencies
count and which campaign a sheet belongs to are decided by the importer. The
output holds personal data; keep it out of git and delete it after the run.
"""
import json
import os
import re
import sys

import openpyxl

HEAD_COL = re.compile(r"^(Рук(?:\s+\S+)?)\s+—\s+(оценка|фидбэк)$")
DATE = re.compile(r"(\d{1,2})\.(\d{1,2})\.(\d{4})")
NUMBER = re.compile(r"^\d+(?:[.,]\d+)?$")
UNIT = re.compile(r"^(.*?)\s*\(([^)]*)\)\s*$")


def text(v):
    return re.sub(r"[ \t ]+", " ", str(v)).strip() if v is not None else ""


def after_colon(s):
    return s.split(":", 1)[1].strip() if ":" in s else s


def read_sheet(ws, file_name, problems):
    head, header_row = {}, None
    for r in range(1, min(ws.max_row, 15) + 1):
        v = text(ws.cell(r, 1).value)
        if v == "Компетенция":
            header_row = r
            break
        if v:
            head[r] = v
    where = f"{file_name} / {ws.title}"
    if header_row is None:
        problems.append(f"{where}: no «Компетенция» header row")
        return None

    name, unit = head.get(1, ""), ""
    m = UNIT.match(name)
    if m:
        name, unit = m.group(1), m.group(2)
    date_text = after_colon(head.get(2, ""))
    dm = DATE.search(date_text)
    date = f"{dm.group(3)}-{int(dm.group(2)):02d}-{int(dm.group(1)):02d}" if dm else ""

    columns = {}
    for c in range(2, ws.max_column + 1):
        h = text(ws.cell(header_row, c).value)
        if not h:
            continue
        hm = HEAD_COL.match(h)
        columns[c] = ("head_mark" if hm.group(2) == "оценка" else "head_feedback", hm.group(1)) if hm \
            else ("assessor", h)

    rows = []
    for r in range(header_row + 1, ws.max_row + 1):
        comp = text(ws.cell(r, 1).value)
        if not comp:
            continue
        row = {"competency": comp, "assessors": {}, "heads": {}, "feedback": {}}
        for c, (kind, who) in columns.items():
            raw = text(ws.cell(r, c).value)
            if not raw:
                continue
            if kind == "head_feedback":
                row["feedback"][who] = str(ws.cell(r, c).value).strip()
                continue
            if not NUMBER.match(raw):
                problems.append(f"{where}: «{comp}» / «{who}»: not a number: {raw!r}")
                continue
            row["assessors" if kind == "assessor" else "heads"][who] = float(raw.replace(",", "."))
        rows.append(row)

    return {
        "file": file_name,
        "department": file_name.split("_", 1)[0],
        "sheet": ws.title,
        "name": name,
        "unit": unit,
        "date": date,
        "date_text": date_text,
        "matrix_name": after_colon(head.get(3, "")),
        "fixation_name": after_colon(head.get(4, "")),
        "note": head.get(5, ""),
        "rows": rows,
    }


def main():
    if len(sys.argv) != 3:
        sys.exit(__doc__)
    folder, out = sys.argv[1], sys.argv[2]
    sheets, problems = [], []
    for file_name in sorted(os.listdir(folder)):
        if not file_name.lower().endswith(".xlsx") or file_name.startswith("~$"):
            continue
        wb = openpyxl.load_workbook(os.path.join(folder, file_name), data_only=True)
        for ws in wb.worksheets:
            sheet = read_sheet(ws, file_name, problems)
            if sheet:
                sheets.append(sheet)
    with open(out, "w", encoding="utf-8") as f:
        json.dump({"sheets": sheets}, f, ensure_ascii=False, indent=1)

    marks = sum(len(r["assessors"]) + len(r["heads"]) for s in sheets for r in s["rows"])
    print(f"{len(sheets)} sheets, {marks} marks -> {out}")
    for p in problems:
        print("PROBLEM:", p)
    if problems:
        sys.exit(1)


if __name__ == "__main__":
    main()
