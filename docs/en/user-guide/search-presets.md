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

1. Configure desired advanced filters (Nearby, Levels, Time, Exclude, Range)
2. Click **Presets** chip in advanced filters bar
3. Click **Save** button in preset form
4. Enter a descriptive name (e.g., "Production Errors", "SSH Debug")
5. Click **OK** or press `Enter`
6. Preset appears in preset list

### Load a Preset (GUI)

1. Click **Presets** chip
2. Select preset from list
3. Filters apply automatically
4. Search re-runs with preset values

### Delete a Preset (GUI)

1. Click **Presets** chip
2. Hover over preset in list
3. Click **×** (delete) icon
4. Confirm deletion

### Desktop and CLI Presets

The two lists are separate. The desktop app keeps presets in the storage of its window
(`localStorage` key `gofle.searchPresets`), the CLI in `search_presets.json` in the
config directory. The desktop app has no export or import button.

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

The import also reads the value of the desktop app's `localStorage` key
`gofle.searchPresets`. The Range and Top settings of a desktop preset are not imported.

## Expected Result

- Preset saved and appears in list
- Loading preset restores all filter values
- Search re-runs automatically
- Presets persist across sessions (each app keeps its own list)

## Verification

1. Configure: Levels=ERROR, Time=today, Exclude=healthcheck
2. Save as "Daily Errors"
3. Clear all filters
4. Load "Daily Errors"
5. Confirm Levels, Time, Exclude restored

## Troubleshooting

| Symptom | Cause | Resolution |
|---------|-------|------------|
| Preset not loading | Damaged preset data | Delete the preset and save it again |
| CLI doesn't see GUI presets | The lists are separate | Create the preset in the CLI viewer (key `P`) or import it from a file |
| Import fails | Invalid JSON | Validate JSON syntax; use exported file as template |
| Preset name conflict | Duplicate name | Delete old preset first or use different name |

## Related Information

- [Advanced Search](search-advanced.md)
- [Search Settings](../../configuration/settings-ui.md#search-settings)
- [CLI Presets Command](../../cli-reference/cli-commands.md#presets)
- [Config Files](../../configuration/config-files.md#search_presetsjson)