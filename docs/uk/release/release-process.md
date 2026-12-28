# Процес релізу

> **Тип сторінки**: Довідка — як збираються релізи й що вони містять.
> **Для кого**: Мейнтейнери, контриб'ютори
> **Перевірено**: 2026-12-28 — за `scripts/release.sh` і `.goreleaser.yaml`

## Призначення

Опис складників процесу релізу. Кроки для мейнтейнера наведено на сторінці
[Випуск релізу](../contributing/releasing.md).

---

## Принципи

- Реліз робиться на локальному комп'ютері. Завдання релізу в CI немає.
- `build.sh` збирає десктопний застосунок у Docker, бо той потребує CGO і Wails.
- GoReleaser збирає CLI, пакує його та створює реліз на GitHub.
- Десктопний застосунок випускається для Linux і Windows на x86-64. Крос-компіляція для ARM64
  або macOS неможлива; там його збирають із вихідного коду.

---

## Що робить `release.sh`

1. Перевіряє, чи актуальні тексти сторонніх ліцензій.
2. Створює тег git, якщо його ще немає.
3. Збирає десктопний застосунок для Linux і Windows через `build.sh`.
4. Копіює зібрані файли й тексти ліцензій у `.goreleaser/staging/`.
5. Надсилає тег і запускає `goreleaser release --clean`.

---

## Опубліковані файли

| Файл | Вміст |
|----------|-------------|
| `gofle-linux-amd64` | Десктопний застосунок для Linux x86-64 |
| `gofle-windows-amd64.exe` | Десктопний застосунок для Windows x86-64 |
| `gofle_<version>_Linux_x86_64.tar.gz` | CLI для Linux x86-64 |
| `gofle_<version>_Linux_arm64.tar.gz` | CLI для Linux ARM64 |
| `gofle_<version>_Windows_x86_64.zip` | CLI для Windows x86-64 |
| `gofle_<version>_Windows_arm64.zip` | CLI для Windows ARM64 |
| `gofle-third-party-licenses.txt` | Тексти ліцензій GoFLE та всього, що до нього входить |
| `checksums.txt` | Суми SHA-256 усіх файлів |

Кожен архів CLI містить `gofle_cli`, `LICENSE.md`, `LICENSES.md`, `README.md`, `CHANGELOG.md`
і `third-party-licenses.txt`.

---

## Версія

Версія, коміт і дата збірки задаються через `-ldflags` у `GoFLE/pkg/version`. Їх показує
`gofle_cli version`; десктопний застосунок показує версію в **Довідці**.

---

## Опис релізу

GoReleaser складає опис релізу на GitHub із комітів. Він пропускає злиття та коміти, що
починаються з `docs:`, `test:`, `chore:` або `ci:`. `CHANGELOG.md` пишуть вручну.

---

## Пов'язані сторінки

- [Випуск релізу](../contributing/releasing.md)
- [Журнал змін](changelog.md)
- [Прапорці скрипта збірки](../getting-started/install-docker.md#прапорці-скрипта-збірки)
