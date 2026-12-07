#!/usr/bin/env python3
"""Convert the approved ЦПС workbooks to JSON for `cmd/cpsimport`.

ДЧР approves one workbook per department, named ЦПС_<ДЕПАРТАМЕНТ>_<дд.мм.гггг>.xlsx,
with one sheet per employee laid out as a card: a column of labelled fields
grouped under section headings, four free-text blocks, and the movement
history table. This script only extracts that structure; all cleaning and
interpretation (dates, event types, matching people) happens in Go, where it
is unit-tested.

Sections are found by their heading text, not by row number — their rows
shift from sheet to sheet — and the movement table's header is asserted, so a
changed template fails loudly instead of importing columns into the wrong
fields.

Usage:  cps_to_json.py <directory with ЦПС_*.xlsx> <output.json>
"""
import datetime
import json
import os
import re
import sys

import openpyxl

FILE_RE = re.compile(r"^ЦПС_(?P<dept>[^_]+)_(?P<d>\d{2})\.(?P<m>\d{2})\.(?P<y>\d{4})\.xlsx$")

FIELD_SECTIONS = {
    "Общая информация", "Профессиональный профиль", "Карьерное развитие",
    "Экспертиза", "Интересы", "Дополнительные данные платформы (исходные)",
}
# Free-text blocks: every non-empty cell, in reading order.
BLOCKS = {
    "Сильные стороны": "strengths",
    "Слабые стороны": "weaknesses",
    "Артефакты": "artifacts",
    "Развитие": "development",
}
HISTORY = "История перемещения"
HISTORY_HEADER = ["дата прихода на должность", "тип", "компания", "дпт", "отдел", "грейд", "должность"]


def cell(v):
    """A cell as text: dates as ISO, whole numbers without '.0'."""
    if v is None:
        return ""
    if isinstance(v, datetime.datetime):
        return v.date().isoformat()
    if isinstance(v, datetime.date):
        return v.isoformat()
    if isinstance(v, float) and v.is_integer():
        return str(int(v))
    return str(v).replace("\r\n", "\n").strip()


def label(v):
    # "Серти-\nфикатов" → "Сертификатов"; collapse the rest of the whitespace.
    s = re.sub(r"-\n", "", cell(v))
    return re.sub(r"\s+", " ", s).strip()


def sheet_record(ws):
    rec = {"sheet": ws.title, "fields": {}, "moves": []}
    for key in BLOCKS.values():
        rec[key] = []
    section = None
    in_table = False
    # A few sheets carry the company / department / section / grade / position
    # of the movement table in a stray block of their own: those five
    # headings in columns C–G somewhere above the table, the values on the
    # next row. They are reattached to the table row that lacks them.
    detached_next, detached = False, None
    for row in ws.iter_rows(min_row=1, max_col=7):
        vals = [cell(c.value) for c in row]
        head = label(row[0].value)
        tail = [label(v).lower() for v in vals[2:7]]
        if section != HISTORY and sum(1 for t in tail if t) >= 3 and all(
                not t or t.startswith(w) for t, w in zip(tail, HISTORY_HEADER[2:])):
            detached_next = True
            vals[2:7] = [""] * 5
            if not any(vals):
                continue
        elif detached_next:
            detached_next = False
            if any(vals[2:7]):
                detached = vals[2:7]
                vals[2:7] = [""] * 5
        if head in FIELD_SECTIONS or head in BLOCKS or head == HISTORY:
            section, in_table = head, False
            continue
        if section == HISTORY:
            if head.lower().startswith("дата прихода"):
                got = [label(v).lower() for v in vals]
                # Some sheets title only the first two columns; the positions
                # are still the template's. A heading that is present must match.
                for want, have in zip(HISTORY_HEADER, got):
                    if have and not have.startswith(want):
                        raise SystemExit(f"{ws.title}: movement table header {got} does not match the template")
                in_table = True
            elif in_table and any(vals):
                rec["moves"].append(vals)
            continue
        if section in BLOCKS:
            rec[BLOCKS[section]].extend(v for v in vals if v)
            continue
        if section in FIELD_SECTIONS and head:
            # First occurrence wins: a few sheets repeat a label lower down.
            rec["fields"].setdefault(head, vals[1])
    if section is None:
        raise SystemExit(f"{ws.title}: no ЦПС sections found — not a ЦПС sheet?")
    if detached:
        bare = [m for m in rec["moves"] if not any(m[2:7])]
        if len(bare) != 1:
            raise SystemExit(f"{ws.title}: movement details {detached} stand apart from the table, "
                             f"and {len(bare)} table rows lack them — cannot tell which row they belong to")
        bare[0][2:7] = detached
    return rec


def main():
    if len(sys.argv) != 3:
        raise SystemExit(__doc__)
    src, out = sys.argv[1], sys.argv[2]
    files = []
    for name in sorted(os.listdir(src)):
        m = FILE_RE.match(name)
        if not m:
            continue
        wb = openpyxl.load_workbook(os.path.join(src, name), data_only=True)
        sheets = [sheet_record(ws) for ws in wb.worksheets]
        for s in sheets:
            if "ФИО" not in s["fields"]:
                raise SystemExit(f"{name} / {s['sheet']}: no «ФИО» field")
        files.append({
            "file": name,
            "department": m["dept"],
            "approved_on": f"{m['y']}-{m['m']}-{m['d']}",
            "sheets": sheets,
        })
    if not files:
        raise SystemExit(f"no ЦПС_<ДЕПАРТАМЕНТ>_<дд.мм.гггг>.xlsx files in {src}")
    with open(out, "w", encoding="utf-8") as f:
        json.dump({"files": files}, f, ensure_ascii=False, indent=1)
    total = sum(len(f["sheets"]) for f in files)
    print(f"wrote {total} sheets from {len(files)} files to {out}")


if __name__ == "__main__":
    main()
