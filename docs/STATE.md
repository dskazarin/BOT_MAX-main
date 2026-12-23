# STATE — точка восстановления

> Файл обновляется в каждом содержательном коммите. Читается прямо из чекаута:
> `cat docs/STATE.md` + `git log -1`. Точка восстановления = HEAD этого коммита.

## Текущая точка
- Родитель: 5636499 (fix(db): нормализация doctors.email — seed + миграция migrateDoctorsEmailLower)
- Ветка: main / origin/main
- Статус: дерево чистое, запушено

## Что сделано в этом коммите
- Введено правило «слепок в коммите»: docs/STATE.md обновляется в каждом
  содержательном коммите и фиксирует состояние разработки в репозитории.
- Первый STATE.md описывает точку 5636499 (сессия 4).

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
- Новый пункт бэклога — назвать.
- B30.15 / B30.11 — при появлении docker.
- node --check — при появлении node.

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

## Ручные сценарии (когда появится браузер/docker)
- Пагинация записей (7 видов, 20/стр): ←/→, disabled на краях,
  независимость списков, на ≤20 навигации нет.
- DLQ-пагинация; retryDeadEntry/exportDeadEntries/syncWorkerFlush;
  create/replay для constant/course_medications, files.
