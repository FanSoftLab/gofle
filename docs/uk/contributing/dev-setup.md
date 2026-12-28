# Середовище розробки

> **Тип сторінки**: Інструкція — підготовка середовища розробки.
> **Для кого**: Контриб'ютори
> **Перевірено**: 2026-12-28

## Призначення

Зібрати GoFLE з клону репозиторію та запустити тести.

---

## Вимоги

Go 1.27+, Node.js 18+, Wails CLI v2, а в Linux ще пакети розробки GTK і WebKitGTK. Команди
встановлення наведено на сторінці [Вимоги](../getting-started/prerequisites.md).

---

## Клонування та збірка

```bash
git clone https://github.com/FanSoftLab/gofle.git
cd gofle

# Код Go вбудовує frontend/dist, тому спершу зберіть фронтенд
cd frontend && npm install && npm run build && cd ..

# Десктопний застосунок → build/bin/gofle
wails build

# Термінальний переглядач
go build -o gofle_cli ./cmd/gofle
```

`gofle_cli` не вбудовує фронтенд, тому збирається без Node.js і Wails.

---

## Цикл розробки

```bash
wails dev
```

Команда запускає застосунок разом із сервером Vite. Зміни у `frontend/src/` видно одразу;
після зміни коду Go Wails перезбирає застосунок. Клавіша `F12` відкриває вебінспектор.

Якщо змінилася сигнатура експортованого методу `App`, оновіть згенерований міст у
`frontend/src/wailsjs/`:

```bash
wails generate module
```

---

## Перевірки

```bash
go vet ./...
go test ./...
golangci-lint run
cd frontend && npx tsc --noEmit && npm test
```

Див. [Тестування](testing.md) та [Правила оформлення коду](coding-conventions.md#лінтери).

---

## Структура проєкту

| Шлях | Вміст |
|------|----------------|
| `main.go`, `app*.go`, `exports.go`, `poll.go` | Десктопний застосунок: вікно, вкладки, пошук, сесії, слідкування |
| `cmd/gofle` | Термінальна версія: команди cobra та переглядач на Bubbletea |
| `pkg/indexer` | Індекс рядків, довільний доступ, слідкування за файлом |
| `pkg/search` | Рушій пошуку та фільтри |
| `pkg/remote` | Спільні інтерфейси для `pkg/ssh` і `pkg/ftp` |
| `pkg/ssh`, `pkg/ftp` | Віддалені логи, перевірка ключів хостів і сертифікатів |
| `pkg/config` | Налаштування, нещодавні логи, сесії, шифрування паролів |
| `pkg/logging`, `pkg/version` | Журнал програми, версія |
| `frontend/` | Інтерфейс: TypeScript і Vite |
| `scripts/` | Скрипти встановлення, релізу та ліцензій |
| `docs/` | Документація англійською та українською |

---

## Залежності

Після будь-якої зміни `go.mod` оновіть тексти ліцензій, які постачаються з GoFLE:

```bash
go mod tidy
scripts/collect-licenses.sh
```

`scripts/release.sh` відмовляється робити реліз, якщо ці тексти застаріли.

---

## Журнал програми

```bash
tail -f ~/.config/gofle/gofle.log
```

---

## Пов'язані сторінки

- [Правила оформлення коду](coding-conventions.md)
- [Тестування](testing.md)
- [Робота з pull request](pr-workflow.md)
