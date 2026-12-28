# Робота з pull request

> **Тип сторінки**: Інструкція — від форку до прийнятої зміни.
> **Для кого**: Контриб'ютори
> **Перевірено**: 2026-12-28

## Призначення

Описати, як надіслати зміну в GoFLE.

---

## Перш ніж почати

- Пошукайте [наявний issue](https://github.com/FanSoftLab/gofle/issues).
- Для великої зміни спершу створіть issue і погодьте підхід.
- Один pull request має містити одну логічну зміну.

---

## Кроки

### 1. Створіть гілку

```bash
git clone https://github.com/YOUR_USERNAME/gofle.git
cd gofle
git remote add upstream https://github.com/FanSoftLab/gofle.git
git checkout -b fix/ssh-timeout
```

Назва гілки починається з типу зміни: `feat/`, `fix/`, `refactor/`, `docs/` або `chore/`.

### 2. Внесіть зміну

Для нової поведінки додайте тест. Якщо зміна видима для користувача, оновіть `CHANGELOG.md`
і сторінки в `docs/en` та `docs/uk`.

### 3. Перевірте її

```bash
go vet ./... && go test ./... && golangci-lint run
cd frontend && npx tsc --noEmit && npm test
```

У репозиторії немає конфігурації CI, тому виконуйте ці команди перед кожним push.

### 4. Зробіть коміт

Використовуйте [Conventional Commits](https://www.conventionalcommits.org/):

```
fix(ssh): stop the tail when the host key changes

The reconnect loop kept trying with the old key.
```

Перший рядок каже, що робить коміт, і має щонайбільше 72 символи. Текст нижче пояснює
причину.

### 5. Відкрийте pull request

Надішліть гілку й відкрийте pull request до `main`. Опишіть, що змінилося, чому та як ви це
перевірили. Для зміни інтерфейсу додайте знімок екрана.

---

## Несумісні зміни

Несумісну зміну спершу обговоріть в issue. Що має зробити користувач, опишіть на сторінці
[Перехід між версіями](../release/migration-guides.md).

---

## Пов'язані сторінки

- [Середовище розробки](dev-setup.md)
- [Правила оформлення коду](coding-conventions.md)
- [Тестування](testing.md)
