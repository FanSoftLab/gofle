# Search Presets

> **Content type**: Task — save, load, and manage named advanced filter combinations.
> **Audience**: All users
> **Prerequisites**: [Advanced Search](search-advanced.md) — filters configured
> **Verified**: 2026-12-23 — matches source code

## Purpose

Save a combination of advanced search filters (Nearby, Levels, Time, Exclude, Range, Top) under a name for quick reuse.

## Prerequisites

- Log file open
- Advanced filters configured as desired
- At least one filter active (otherwise preset saves empty state)

## Procedure

### Save a Preset (GUI)

1. Set the advanced filters
2. Click the **Presets** chip
3. Enter a name (e.g., "Production Errors")
4. Click **Save**. If the name is taken, GoFLE asks before it replaces the preset

The search text is not saved, only the filters.

### Load a Preset (GUI)

1. Click the **Presets** chip
2. Click the preset. The filters are applied and the search runs again

### Delete a Preset (GUI)

1. Click the **Presets** chip
2. Click **×** next to the preset. It is deleted at once

### Desktop and CLI Presets

The desktop app and the CLI viewer (key `P`) use one list, `search_presets.json` in the
config directory. Some settings differ:

| Setting | Desktop app | CLI viewer |
|---------|-------------|------------|
| Search text and its options | Not saved. Loaded if the preset has them | Saved and loaded. A preset without them keeps the current search |
| Context lines | Always from Settings → Search | Saved and loaded |
| Range by line numbers | Loaded; cannot be set | Saved and loaded |
| From cursor, last N lines | Saved and loaded | Loaded for the open log |
| Top | Saved and loaded | Ignored |

Presets from older desktop versions move to the shared list at the first start. If the
name is taken by a different preset, "(2)" is added to the name.

### CLI Preset Management

```bash
# List presets
gofle presets list

# Export presets
gofle presets export > my-presets.json
gofle presets export my-presets.json

# Import presets
gofle presets import my-presets.json
```

**Preset JSON format**:
```json
[
  {
    "name": "Production Errors",
    "filter": {
      "levels": ["ERROR"],
      "exclude_patterns": ["healthcheck"],
      "nearby_query": "UserService",
      "nearby_mode": "before",
      "nearby_window": 15,
      "time_from": "2026-10-01 00:00:00",
      "time_to": "2026-10-07 23:59:59"
    }
  }
]
```

## Expected Result

- Preset saved and appears in list
- Loading preset restores all filter values
- Search re-runs automatically
- Presets persist across sessions and are the same in the desktop app and the CLI

## Verification

1. Configure: Levels=ERROR, Time=today, Exclude=healthcheck
2. Save as "Daily Errors"
3. Clear all filters
4. Load "Daily Errors"
5. Confirm Levels, Time, Exclude restored

## Troubleshooting

| Symptom | Cause | Resolution |
|---------|-------|------------|
| "search_presets.json is damaged" | The file is not valid JSON | Fix or delete the file |
| Import fails | Invalid JSON | Validate JSON syntax; use exported file as template |
| Preset name conflict | Duplicate name | Replace the preset or use another name |

## Related Information

- [Advanced Search](search-advanced.md)
- [Search Settings](../../configuration/settings-ui.md#search-settings)
- [CLI Presets Command](../../cli-reference/cli-commands.md#presets)
- [Config Files](../../configuration/config-files.md#search_presetsjson)
