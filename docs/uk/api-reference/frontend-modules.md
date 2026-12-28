# Модулі фронтенду

> **Тип сторінки**: Довідка — модулі TypeScript у `frontend/src/`.
> **Для кого**: Розробники фронтенду, контриб'ютори
> **Перевірено**: 2026-12-22 — за кодом програми

## Призначення

Опис того, що робить і що експортує кожен модуль фронтенду. Фронтенд написано на звичайному
TypeScript і зібрано через Vite, без UI-фреймворку. Розмітка лежить у `frontend/index.html`.

## Модулі

| Файл | Що експортує | Призначення |
|------|---------|---------|
| `main.ts` | нічого | Точка входу: створює модулі, запускає пошук, обробляє скорочення, події та відновлення під час запуску |
| `app_context.ts` | `AppContext`, `TabData`, `TabGroup`, `StripEntry` | Спільний стан і посилання на DOM, які передаються модулям |
| `tab_manager.ts` | `TabManager` | Вкладки, групи, зміна порядку перетягуванням, збереження сесії |
| `virtual_scroller.ts` | `VirtualScroller`, `LogLineData`, `FetchLinesCallback` | Малює лише видимі рядки панелі |
| `log_highlighter.ts` | `LogHighlighter` | HTML одного рядка з позначеними збігами |
| `search_advanced.ts` | `AdvancedSearchBar`, `AdvFilterState` | Кнопки, форми та пресети розширених фільтрів |
| `input_history.ts` | `InputHistory` | Список історії поля пошуку |
| `modal_controller.ts` | `ModalController` | Діалоги останніх файлів і переходу до рядка |
| `modal_keys.ts` | `initModalKeys`, `topModal` | Escape, Enter, Tab і фокус у всіх діалогах |
| `menu_position.ts` | `showMenuAt` | Розташування контекстного меню в межах вікна |
| `ssh_handler.ts` | `SSHHandler` | Форма підключення SSH/FTP, огляд каталогів сервера, запит довіри |
| `settings_manager.ts` | `SettingsManager`, `getPrefs`, `AppPrefs`, функції `apply*` | Завантажує, застосовує та зберігає налаштування |
| `context_menu.ts` | `ContextMenu` | Контекстні меню |
| `help_modal.ts`, `help_content.ts` | `HelpModal`, `HELP_SECTIONS`, `LICENSE_ENTRIES` | Вікно довідки (F1) та його тексти |
| `toast.ts` | `initToasts`, `showToast` | Сповіщення |
| `confirm_dialog.ts` | `showConfirm` | Діалог підтвердження |
| `i18n.ts` | `initI18n`, `t`, `setLang`, `getLang`, `resolveLang`, `resolveTheme`, `applyI18n` | Переклади |
| `i18n/en.json`, `i18n/uk.json` | | Тексти інтерфейсу |
| `style.css` | | Світла й темна теми |
| `wailsjs/` | | Створено командою `wails generate module`; не редагуйте |

## Основні модулі

### `AppContext`

Один об'єкт, створений у `main.ts`. Він тримає стан (`tabs`, `groups`, `strip`,
`activeTabId`), елементи DOM, два скролери та дії, які модулі викликають один в одного,
наприклад `triggerSearch` і `saveSession`.

`strip` — порядок у рядку вкладок. Група займає в ньому один запис; вкладки групи перелічено в
`TabGroup.memberIds`. Бекенд зберігає цю структуру, але не змінює її.

### `VirtualScroller`

```typescript
new VirtualScroller(viewportId: string, fetchCallback: FetchLinesCallback)
type FetchLinesCallback = (start: number, count: number) => Promise<LogLineData[]>
```

Екземплярів два: `mainScroller` читає рядки через `GetLogLines`, `filterScroller` — через
`GetFilteredLines`. Основні методи:

| Метод | Опис |
|--------|-------------|
| `setTotalLines(total, dataKey?)` | Задати кількість рядків |
| `render(force?)`, `relayout()`, `refreshMetrics()` | Перемалювати або знову виміряти рядки |
| `scrollToIndex(lineIndex)`, `scrollToBottom()` | Прокрутити |
| `getViewAnchor()`, `setViewAnchor(index, fraction?)` | Запам'ятати й відновити позицію вкладки |
| `setHighlightTerms(terms)` | Задати, що підсвічувати |
| `setWordWrap(enabled)` | Увімкнути або вимкнути перенос рядків |
| `invalidateLineCache()` | Відкинути завантажені рядки |
| `getSelectedIndices()`, `copySelection()`, `copySelectionNumbered()` | Виділення та копіювання |

### `LogHighlighter`

```typescript
static highlightLine(text: string, searchQuery?: string, isRegex?: boolean): string
static highlightLineMulti(text: string, terms: { q: string; cls: string; isRegex?: boolean }[]): string
```

Повертає екранований HTML. Рядок показує щонайбільше 64 КБ тексту, далі йде позначка `… +N MB`.
Якщо збіги перекриваються, перевагу має останній.

Регулярні вирази обробляє `App.HighlightRegex`, а не браузер. Його підключає
`setRegexMatcher(matcher)`. Поки відповіді немає, HTML не містить позначок для регулярних
виразів, а `LogHighlighter.pending` дорівнює true; потім слухачі, додані через
`onMatchesReady`, малюють ці рядки знову.

### `AdvancedSearchBar`

`toFilterMap(totalLines)` створює об'єкт фільтрів для `SearchLinesAdvanced`.
`hasAdvanced()` каже, чи задано хоч один фільтр.

Пресети спільні з CLI. `stateToPreset` і `presetToState` перетворюють стан фільтрів на
`config.SearchPreset` і назад. `migrateLegacyPresets` переносить пресети старіших версій із
`localStorage`.

### `SettingsManager`

`loadAndApply()` читає `GetSettings` і застосовує результат, зокрема тему та мову. Зміни в
діалозі застосовуються й зберігаються через `SaveAppSettings`.

### `i18n`

`t(key, params?)` повертає текст і підставляє значення замість `{name}`. Якщо ключа немає,
береться український текст, а потім сам ключ. `applyI18n()` заповнює елементи з атрибутами
`data-i18n`. Нові ключі додавайте в обидва файли JSON.

### `showToast`

```typescript
showToast(message: string, kind: 'error' | 'info' = 'error', ms = 6000): void
```

## Тести

Тести Vitest лежать у `frontend/test/`. Запускайте їх у каталозі `frontend/`:

```bash
npx vitest run
npx tsc --noEmit
```

## Пов'язані сторінки

- [Міст Wails](wails-bridge.md)
- [Пакети Go](go-packages.md)
- [Код фронтенду](https://github.com/FanSoftLab/gofle/tree/main/frontend/src)
