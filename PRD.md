# Product Requirements

## Goal
Beginner-friendly native Go task CRUD API with local persistence and a usable browser demonstration.

## Users and journeys
Learner: run locally, inspect endpoints, create/update/filter tasks, understand standard-library HTTP and SQL.

## Requirements
Task fields: integer ID, title (required, max 150), description (max 2000), status (`pending`, `in_progress`, `completed`), priority (`low`, `medium`, `high`), optional RFC3339 due date, UTC created/updated/completed timestamps. Create/read/list/replace/patch/delete; filter/search/paginate/sort; SQLite migrations; JSON errors; basic middleware; UI; OpenAPI; tests.

## Non-functional
Standard library HTTP; no auth; parameterized SQL; CGO-free SQLite; bounded request and client memory; loopback development bind; zero paid dependencies.

## Exclusions / acceptance status
No accounts, shared public hosting, external APIs, Redis, or JS framework. Current milestone has working local CRUD/UI and tests; documented unfinished features include full interactive docs, real CORS configuration, request IDs, browser E2E, deployment and published screenshots.
