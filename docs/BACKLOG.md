# BACKLOG — ранжированный список работ

> Носитель бэклога. Верхний открытый пункт = следующий кандидат в работу.
> При закрытии пункта: статус → ЗАКРЫТО, проставить hash коммита,
> перенести запись в docs/STATE.md → «Закрыто из бэклога / „ДАЛЬШЕ“».

## Формат записи
- **ID** — `B30.xx` (сквозная нумерация) или `TECH.xx` для инфраструктурных.
- **Статус** — ОТКРЫТ / ЗАБЛОКИРОВАН / ЗАКРЫТО.
- **Зависимость** — `—` / `docker` / `node` / `браузер`.
- **Коммит** — hash при закрытии.

## Открытые

| ID | Пункт | Статус | Зависимость | Коммит |
|---|---|---|---|---|
| TECH.09 | Рефакторинг authEnforceEnabled: убрать/сделать сбрасываемым sync.Once (тестируемость enforce-веток) | ОТКРЫТ | — | — |

## Заблокированные

| ID | Пункт | Статус | Зависимость | Коммит |
|---|---|---|---|---|
| B30.15 | (из STATE) | ЗАБЛОКИРОВАН | docker | — |
| B30.11 | UI-smoke | ЗАБЛОКИРОВАН | docker | — |
| TECH.02 | node --check (долг) | ЗАБЛОКИРОВАН | node | — |
| TECH.08 | Покрыть S3-путь (newS3Storage/Get/loadS3Cfg/migrateToS3) — integration | ЗАБЛОКИРОВАН | docker | — |
| TECH.07b | Enforce-ветки authMiddleware/resolveDoctorID (401 без/невалидный токен; resolve enforce) — заблокировано sync.Once | ЗАБЛОКИРОВАН | рефакторинг authEnforceOnce (TECH.09) | — |

## Закрытые

| ID | Пункт | Статус | Зависимость | Коммит |
|---|---|---|---|---|
| — | LOWER(email) в getDoctorByEmail | ЗАКРЫТО | — | 5636499 |
| — | plan-тесты под другие горячие запросы | ЗАКРЫТО | — | разведка (сессия 3) |
| — | «другие списки» (encounters-таймлайн, history, renderRecords) | ЗАКРЫТО | — | сессия 3 |
| TECH.01 | Завести docs/BACKLOG.md как носитель бэклога | ЗАКРЫТО | — | 6f2aa98 |
| TECH.03 | Триаж покрытия тестами: 60.0% (без кэша, -coverpkg); непокрыт HTTP-слой encounters/consent/patient_auth, частично auth.go; main/registerRoutes — не кандидаты | ЗАКРЫТО | — | 937d06a |
| TECH.04a | HTTP-тесты encounters: byID (роутинг), prefill, canRead/canMutate (RBAC), Get — 21 тест | ЗАКРЫТО | — | 5b9bcee |
| TECH.04b | HTTP-тесты encounters: Create/Update/Finish/Delete (+audit) — 20 тестов | ЗАКРЫТО | — | 2a0b2f6 |
| TECH.05a | HTTP-тесты patient_auth: login/refresh/logout/dev-hash/middleware — 25 тестов | ЗАКРЫТО | — | 876cdd7 |
| TECH.05b | Юнит-тесты хелперов patient_auth: normalizeLogin/nowUTC/FromCtx/account/JTI/revoke* — 15 тестов | ЗАКРЫТО | — | b456204 |
| TECH.06 | HTTP-тесты consent-слоя (handleConsents/ByID/roleOf/List/listConsentsFor*/queryConsents) + cookies (set/clearPatientCookies) — ~20 тестов | ЗАКРЫТО | — | b519084 |
| TECH.07a | HTTP-тесты auth: changePassword/refresh/resetConfirm + soft-mode authMiddleware/resolveDoctorID — ~19 тестов | ЗАКРЫТО | — | 064f391 |
