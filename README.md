# HR Progress

Competency assessment for an HR department. Several assessors score an employee against the
competency matrix for their department and grade; the gaps become development zones, and people who
share them are formed into learning groups.

Go (chi, pgx) and PostgreSQL 16 on the backend, React with Ant Design on the front, Caddy in front
of both.

## Run it

```sh
cp deploy/.env.example deploy/.env    # set JWT_SECRET: openssl rand -hex 32
make up                               # http://localhost:8080
```

The first start applies the migrations and creates the admin account from
`BOOTSTRAP_ADMIN_USERNAME` and `BOOTSTRAP_ADMIN_PASSWORD`. Change the password before real use.

## Develop

```sh
make backend-dev      # API, needs PostgreSQL on :5432
make frontend-dev     # Vite dev server
make backend-test
```

| Path | What is there |
|---|---|
| `backend/cmd/server` | the API server |
| `backend/internal` | assessments, competencies, employees, access rules, 1F sync |
| `backend/cmd/*import` | loaders for questionnaires and assessments held outside the platform |
| `backend/migrations` | database schema, up and down |
| `frontend/src` | the web client |

## Licence

GPL-3.0, see [LICENSE](LICENSE).
