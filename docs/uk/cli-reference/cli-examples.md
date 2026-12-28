# Приклади CLI

> **Тип сторінки**: Інструкція — приклади для типових завдань.
> **Для кого**: Користувачі терміналу, автоматизація
> **Перевірено**: 2026-12-28 — команди та прапорці відповідають `gofle_cli --help`

## Призначення

Показати, як виконувати типові завдання за допомогою `gofle_cli`. Усі прапорці описано на
сторінці [Команди CLI](cli-commands.md).

---

## Локальні файли

```bash
gofle_cli /var/log/syslog
gofle_cli /var/log/app.log.1.gz
```

---

## SSH

```bash
# Запитати пароль і показати каталоги сервера
gofle_cli ssh user@10.0.0.5

# Відкрити один файл
gofle_cli ssh deploy@10.0.0.5 --remote /var/log/app.log

# Інший порт і приватний ключ
gofle_cli ssh deploy@10.0.0.5 -p 2222 -k ~/.ssh/id_ed25519 --remote /var/log/nginx/access.log
```

---

## FTP і FTPS

```bash
# Явний FTPS (за замовчуванням)
gofle_cli ftp user@ftp.example.com --remote /logs/app.log

# Неявний FTPS
gofle_cli ftp user@ftp.example.com --port 990 --remote /logs/app.log --tls implicit

# Звичайний FTP, без шифрування
gofle_cli ftp user@ftp.example.com --remote /logs/app.log --tls none
```

---

## Виведення в stdout

```bash
# Відфільтрувати
gofle_cli ssh user@host --remote /var/log/app.log --dump | grep ERROR

# Порахувати рядки
gofle_cli ssh user@host --remote /var/log/app.log --dump | wc -l

# Зберегти копію
gofle_cli ssh user@host --remote /var/log/app.log --dump > app.log
```

`--dump` виводить файл один раз і завершує роботу. За новими рядками він не стежить.

---

## Нещодавні логи, пресети, сесія

```bash
# Відкрити третій запис зі списку останніх
gofle_cli recent open 3

# Скопіювати пресети на інший комп'ютер
gofle_cli presets export my-presets.json
gofle_cli presets import my-presets.json

# Відкрити вкладки останньої сесії
gofle_cli session restore
```

---

## Скрипти

Скрипт не може відповісти на запит пароля, тому використовуйте приватний ключ без парольної
фрази. Хост уже має бути у файлі `known_hosts` GoFLE: спершу підключіться один раз вручну.

### Щоденна перевірка помилок

```bash
#!/bin/bash
# /etc/cron.daily/check-errors
KEY=/root/.ssh/logs_ed25519
errors=$(gofle_cli ssh logs@prod-server -k "$KEY" --remote /var/log/app.log --dump | grep -c ERROR)
if [ "$errors" -gt 0 ]; then
    echo "Found $errors errors" | mail -s "Production errors" ops@example.com
fi
```

### Архівування вчорашнього логу

```bash
#!/bin/bash
day=$(date -d yesterday +%F)
gofle_cli ssh logs@log-server -k ~/.ssh/logs_ed25519 \
    --remote "/var/log/app-$day.log" --dump | gzip > "app-$day.log.gz"
```

---

## Пов'язані сторінки

- [Огляд CLI](cli-overview.md)
- [Команди CLI](cli-commands.md)
- [Клавіші переглядача CLI](cli-viewer-keys.md)
- [SSH-підключення](../troubleshooting/ssh-connection.md)
