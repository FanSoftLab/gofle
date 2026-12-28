# Тестування

> **Тип сторінки**: Довідка — як запускати й писати тести.
> **Для кого**: Контриб'ютори
> **Перевірено**: 2026-12-28

## Призначення

Опис тестів бекенду на Go і фронтенду на TypeScript.

---

## Тести Go

Тести використовують лише стандартний пакет `testing`. Вони лежать у файлах `*_test.go` поруч
із кодом.

```bash
# Усі тести; потрібен каталог frontend/dist
go test ./...

# З детектором гонок, повільніше
go test -race ./...

# Один пакет або один тест
go test ./pkg/search
go test ./pkg/search -run TestName -v

# Бенчмарки
go test -run '^$' -bench=. ./pkg/search
```

- Якщо функція має багато варіантів вхідних даних, використовуйте таблицю випадків.
- Створюйте файли в `t.TempDir()`, щоб тест ніколи не торкався справжньої директорії
  конфігурації.
- Код SSH і FTP перевіряйте на сервері, запущеному всередині тесту, а не на справжньому хості.
- Функції-приклади (`ssh_example_test.go`) теж виконуються й перевіряються.

---

## Тести фронтенду

Тести використовують Vitest із jsdom. Вони лежать у `frontend/test/`.

```bash
cd frontend
npm test                                    # усі тести
npx vitest run test/search_advanced.test.ts # один файл
npx vitest                                  # запускати знову після кожної зміни
npx tsc --noEmit                            # перевірка типів
```

---

## Перевірка зі справжнім сервером

Дві програми відкривають лог на справжньому сервері й виводять отримане. Запускайте їх перед
релізом або після змін у `pkg/ssh` чи `pkg/ftp`. Прапорці показує `-h`.

```bash
go run ./scripts/ssh-live-integration -h
go run ./scripts/ftp-live-integration -h
```

---

## Інші перевірки

```bash
go vet ./...
golangci-lint run
govulncheck ./...
scripts/collect-licenses.sh --check
```

Лінтер описано на сторінці [Правила оформлення коду](coding-conventions.md#лінтери).
`govulncheck` встановлюється командою
`go install golang.org/x/vuln/cmd/govulncheck@latest`.

---

## Пов'язані сторінки

- [Середовище розробки](dev-setup.md)
- [Правила оформлення коду](coding-conventions.md)
- [Робота з pull request](pr-workflow.md)
