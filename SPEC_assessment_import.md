# Spec — Import of assessments held outside the platform

Status: **implemented**. Date: 2026-12-15.
Source: ДЧР's archive of «индивидуальные оценки» workbooks for the spring-2026
assessments — one workbook per department, one sheet per employee. The
workbooks and the plan of the run hold personal data and are not in git.

## Decisions (2026-12-15)

- **One campaign per department round**, not one per group. The date of each
  group is kept on the marks (`assessment_scores.assessed_at`).
- **A round whose dates ДЧР does not know** gets an approximate campaign period
  and marks without a date.
- **People who have managers' marks but were not assessed** go into a separate
  campaign with no assessors. In a campaign that has assessors they would never
  get a matrix mark: a cell is final only once every required assessor scored it.
- **Hard skills are not loaded.** The sheets of two departments list about
  forty knowledge items that the competency catalog does not have; loading them
  means designing that part of the catalog first.
- **People who are in no HR system get an account** — after checking the 1F
  list for another spelling of their name.
- **Left or changed grade** — loaded all the same. A deactivated employee is an
  assessee like any other.
- **Campaigns are created under review** (`admin_review`). ДЧР confirms and
  publishes them in the platform; employees see nothing before that.

## Sheet layout

| Cell | Content |
|---|---|
| A1 | Employee's name, optionally with a unit in brackets |
| A2 | «Дата ассессмента: …» — a date, or text when there is none |
| A3, A4 | Matrix and fixation names (informational) |
| Row 7 | Header: «Компетенция», one column per assessor, then «Рук Отд / Рук Дпт / Рук ДЧР — оценка» and «… — фидбэк» |
| Rows 8+ | One competency per row, marks 0–10 |

## Pipeline

1. `scripts/assessment_to_json.py <folder> marks.json` — reads the workbooks
   (the Go module deliberately has no xlsx reader for this). A non-numeric mark
   stops the conversion.
2. `assessimport -file marks.json -plan plan.json [-onef payload.json]` — dry
   run: does everything in a transaction and rolls it back.
3. The same with `-commit`.

The **plan** carries what the workbooks cannot say: the campaigns (title,
workbook prefixes, period), the manager-only campaign, the role of a
non-standard manager column, name spellings the matcher cannot resolve, people
to create, sheets to skip. See `internal/assessimport.Plan`.

## Rules

- **Routing.** A sheet with assessors' marks goes to the campaign of its
  workbook; a sheet with managers' marks only goes to the manager-only
  campaign; a sheet without marks is skipped and listed.
- **People.** A name the plan maps must be found letter for letter. Any other
  name goes through the matcher of the questionnaire import, which refuses
  rather than guess. Every non-exact match is listed for review.
- **Assessors.** The campaign's assessor group is everyone who scored anyone in
  it. Each employee is tied explicitly to the assessors who scored *them*, so an
  assessor who sat out one group does not hold its marks back.
- **Assessors' marks** are stored under the assessor, role `ASSESSOR`.
- **Managers' marks** are stored under the HR admin named in the plan, in the
  role of the column (`HEAD`, `DEPT_HEAD`, `DCR_HEAD`) — the way the platform
  stores a mark HR enters on a manager's behalf. A comment lands on the same row.
- **Marks** are rounded to one decimal (the column's precision).
- **Criteria** of a campaign are the catalog competencies its sheets have marks
  for, in catalog order.
- **Matrix marks** are not written by the import. After the commit it runs the
  platform's own consolidation and compares the result with what the dry run
  predicted.

## What stops a commit

A sheet with marks whose person is not in the platform (resolve it in the plan:
`names`, `create` or `skip`); an assessor who is not in the platform; one person
twice in a campaign; a person listed as their own assessor; a manager column
without a role; two columns giving one role two marks; a mark outside 0–10; a
campaign with the same title already there. `-replace` reloads an existing
campaign, never a confirmed or published one.

## Creating people

An account is created only when the 1F list (`-onef`) has nobody by that name.
If 1F does list the person and the sync still never loads them (their company
is on the sync's ignore list), the plan must say so in `not_in_sync`. Accounts
get a random password and `must_change_password`; HR issues credentials through
the usual reset. A person the platform already has is not created again.

## Platform change

`last_assessment_at` on the profile was the moment of publication. It is now
the day the person was assessed: the day of their latest mark, or the
campaign's last day when the marks carry no date — never later than that last
day or than the moment of publication, and never earlier than a date already on
the profile. For a campaign published as it is scored nothing visible changes;
for one loaded from an archive the profile shows when it was held.

## Not covered

- Hard skills (see Decisions).
- The matrix/fixation names on the sheets are not stored.
