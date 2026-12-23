# STATE — точка восстановления

> Файл обновляется в каждом содержательном коммите. Читается прямо из чекаута:
> `cat docs/STATE.md` + `git log -1`. Точка восстановления = HEAD этого коммита.

## Текущая точка
- Родитель: 0c16d13 (docs(backlog): TECH.04a закрыт (5b9bcee); STATE Родитель 5b9bcee)
- Ветка: main / origin/main
- Статус: дерево чистое, запушено

## Что сделано в этом коммите
- TECH.04b: HTTP-тесты encounters — Create (7: invalid json/no patient_id/
  not found/bad kind/doctor forced own/admin sets doctor/success+audit),
  Update (3: invalid json/finished 403/invalid status 400),
  Finish (5: 404/admin 403/foreign 403/already finished 400/success+audit),
  Delete (5: 404/admin 403/foreign 403/not draft 403/success 204+audit).
  20 тестов, файл backend/encounters_crud_write_http_test.go.
- Покрытие: 60.0% -> 63.2% (04a+04b).

## Инварианты и договорённости (действуют до отмены)
- doctors.email хранится в lowercase: seed (seedAdminRoles) + миграция
  migrateDoctorsEmailLower (идемпотентна, чек дублей по LOWER(email) до UPDATE).
  Вызов в InitDB между migrateEncountersDoctorIdNullable и db.Ping().
- UNIQUE на doctors.email — по точному значению (DDL + idx_doctors_email),
  не по LOWER; дубли по регистру ловит чек в migrateDoctorsEmailLower.
- newFileTestDB(t) = InitDB + t.Cleanup(db.Close); defer db.Close() в тестах не нужен.
- InitDB вызывает seedAdminRoles → в тестовой БД всегда есть ADMIN-001
  (admin@botmax.local); тестовые id ('D1','D2') с ним не конфликтуют.

## Закрыто из бэклога / «ДАЛЬШЕ»
- LOWER(email) в getDoctorByEmail (пункт «ДАЛЬШЕ» сессии 3) — ЗАКРЫТО
  коммитом 5636499.
- (сессия 3) plan-тесты под другие горячие запросы — ЗАКРЫТО разведкой.
- (сессия 3) «другие списки» — ЗАКРЫТО (encounters-таймлайн пагинирован,
  history в Chart.js не DOM, renderRecords пагинирован).

## Открыто / следующий старт
- Бэклог вынесен в docs/BACKLOG.md (ранжированный список).
  Следующий кандидат = верхний ОТКРЫТЫЙ пункт в BACKLOG → TECH.05
  (покрытие HTTP-слоя patient_auth: login/refresh/logout).
- B30.15 / B30.11 / TECH.08 — при появлении docker (см. BACKLOG → Заблокированные).
- TECH.02 — при появлении node (см. BACKLOG → Заблокированные).

## Блокеры
- docker UNAVAILABLE → B30.15, UI-smoke B30.11 недоступны.
- node НЕТ → node --check недоступен (долг). Фронт проверяется статически.

## Уроки / грабли
- Go не в PATH по умолчанию: тулчейн в ~/go-toolchain/go/bin (go1.26.0),
  в каждом новом шелле: export PATH=~/go-toolchain/go/bin:$PATH.
- Патч-скрипты/heredoc применяются только в том шелле, куда вставлены;
  между сессиями не сохраняются. gofmt -w падает на первом отсутствующем
  аргументе.
- Python-патч с assert s.count(old)==1 — самопроверка якорей.
- Отступы по файлам: Go — табы, patient_card.html (JS) — пробелы (4/8).
- Plan-тест: assert "SCAN encounters" ложно ловит covering-scan;
  полный скан таблицы — SCAN encounters без USING.
- Кириллица/стрелки в JS-патчах — через \uXXXX в Python-строке,
  после патча проверять грепом реальные символы.
- Вставка markdown в шелл без heredoc: bash исполняет строки как команды
  и создаёт пустые файлы с кириллическими именами. Лечится
  `cat > file <<'EOF'` (закавыченный делимитер).
- `git diff` открывается в пагинаторе (`:`) и блокирует последующие
  команды в цепочке — использовать `git --no-pager diff`.

## Ручные сценарии (когда появится браузер/docker)
- Пагинация записей (7 видов, 20/стр): ←/→, disabled на краях,
  независимость списков, на ≤20 навигации нет.
- DLQ-пагинация; retryDeadEntry/exportDeadEntries/syncWorkerFlush;
  create/replay для constant/course_medications, files.
