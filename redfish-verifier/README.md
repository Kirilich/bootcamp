# redfish-verifier

Минимальный верификатор Redfish/Swordfish-сервисов против CSDL-схем на Go.
Никаких внешних зависимостей — только стандартная библиотека.

## Что делает

1. Рекурсивно парсит все `.xml` файлы в указанной папке (CSDL-схемы Redfish
   core + Swordfish), строит реестр типов с учётом наследования `BaseType`.
2. Логинится на сервис через стандартный Redfish Session Auth
   (`POST /redfish/v1/SessionService/Sessions`) и достаёт токен из
   `X-Auth-Token` (или из тела ответа, если сервис возвращает его там).
3. Обходит дерево ресурсов начиная с `/redfish/v1` по ссылкам `@odata.id`.
4. Для каждого ресурса резолвит `@odata.type` в реестре и:
   - проверяет, что все свойства с аннотацией `Redfish.Required`
     присутствуют в ответе;
   - подсвечивает предупреждением свойства, которых нет ни в самом типе,
     ни в цепочке `BaseType` (вероятный OEM или опечатка).

## Сборка

```bash
cd redfish-verifier
go build -o verifier ./cmd/verifier
```

Требуется только Go 1.21+, никакого `go.sum`/интернета для сборки не нужно.

## Конфигурация через JSON-файл

Вместо длинной командной строки можно один раз описать запуск в JSON-файле
и указывать только его:

```json
cd redfish-verifier
go build -o verifier ./cmd/verifier
```

Запуск:
```bash
./verifier --config config.json
```

**Приоритет значений:** явно указанный флаг в командной строке > значение
из `config.json` > встроенное значение по умолчанию. То есть можно держать
базовый `config.json` для повседневного прогона, а для разовой проверки
конкретной ветки просто добавить `--start`, не трогая сам файл:

```bash
./verifier --config config.json --start /redfish/v1/Storage
```

Поля `token`/`username`+`password` в конфиге взаимозаменяемы — как и в CLI,
если задан `token`, логин через `username`/`password` не выполняется.

## Тесты

```bash
go test ./...
```

Покрывает: парсинг CSDL и наследование `BaseType` (`internal/csdl`), Session-логин
и оба варианта передачи токена (`internal/client`), загрузку JSON-конфига
(`internal/config`), и — самое главное — каждую проверку валидатора по
отдельности (`internal/validator`): обязательные поля, типы `Edm.*`, enum,
`Collection`, согласованность `Members`/`Members@odata.count`/`nextLink`,
`Id` vs URI (с исключением ServiceRoot), самосогласованность `@odata.id`,
предупреждения о недекларированных свойствах, и поведение краулера
(обход ссылок, отсутствие повторных посещений, обработка HTTP-ошибок и
битого JSON).

С покрытием:
```bash
go test ./... -cover
```

## Запуск под ваш случай

Ваш эмулятор ожидает токен именно в `Authorization: Bearer <token>`
(это уже выяснено эмпирически), поэтому `--auth-header` можно не указывать —
это значение по умолчанию.

```bash
./verifier \
  --base-url http://localhost:8080 \
  --schema-dir /home/desktop/schemas/schemas-csdl \
  --username admin \
  --password admin \
  --start /redfish/v1
```

Если хотите использовать уже полученный токен вместо логина:

```bash
./verifier \
  --base-url http://localhost:8080 \
  --schema-dir /home/desktop/schemas/schemas-csdl \
  --token "$TOKEN"
```

Обратите внимание: верификатор ходит напрямую на порт 8080 (сам эмулятор),
nginx-прокси на 8090 тут не нужен — трейлинг-слэш он не добавляет, в отличие
от DMTF Redfish-Service-Validator.

Чтобы проверить только конкретную ветку (например, только `Storage`, пока
остальные ресурсы не реализованы):

```bash
./verifier \
  --base-url http://localhost:8080 \
  --schema-dir /home/desktop/schemas/schemas-csdl \
  --username admin --password admin \
  --start /redfish/v1/Storage
```

Флаг `--verbose` выводит все находки, включая PASS — по умолчанию печатаются
только FAIL/WARN, чтобы отчёт был компактным.

## Известные ограничения (v1, есть куда расти)

- Проверяется только присутствие обязательных свойств — типы значений
  (`Edm.String`/`Edm.Int64`/enum и т.д.) пока не сверяются.
- Нет проверки `Redfish.Deprecated`, `Permissions`, `Revisions` и других
  OData/Redfish-аннотаций.
- `Annotations`-блоки с внешним `Target=` (вместо инлайн `<Annotation>`
  внутри `<Property>`) не разбираются — если в ваших схемах `Required`
  задаётся именно так, эти случаи будут пропущены.
- Нет HTML/JSON-отчёта — только текстовый вывод в stdout.

Это осознанно маленький, читаемый каркас, который проще расширять
инкрементально, чем чинить готовый большой инструмент под чужой auth-квирк.
