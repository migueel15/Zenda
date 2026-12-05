package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/migueel15/Zenda/core/internal/clipboard"
	"github.com/migueel15/Zenda/core/internal/config"
	"github.com/migueel15/Zenda/core/internal/dory"
	"github.com/migueel15/Zenda/core/internal/googlecalendar"
	"github.com/migueel15/Zenda/core/internal/hyprland/binds"
	"github.com/migueel15/Zenda/core/internal/location"
	"github.com/migueel15/Zenda/core/internal/paths"
	"github.com/migueel15/Zenda/core/internal/secrets"
	"github.com/migueel15/Zenda/core/internal/stt"
	"github.com/spf13/cobra"
)

const (
	keyGoogleClientID      = "ZENDA_GOOGLE_CLIENT_ID"
	keyGoogleClientSecret  = secrets.GoogleClientSecret
	keyGoogleCalendars     = "ZENDA_GOOGLE_CALENDARS"
	keyWeatherLocation     = "ZENDA_WEATHER_LOCATION"
	keyWeatherLat          = "ZENDA_WEATHER_LAT"
	keyWeatherLon          = "ZENDA_WEATHER_LON"
	keyUIFontScale         = "ZENDA_UI_FONT_SCALE"
	keyUIRounding          = "ZENDA_UI_ROUNDING"
	keyWidgetSpotify       = "ZENDA_WIDGET_SPOTIFY"
	keyScreenshotDir       = "ZENDA_SCREENSHOT_DIR"
	keyWidgetDiscord       = "ZENDA_WIDGET_DISCORD"
	keyBatteryWarning      = "ZENDA_BATTERY_WARNING"
	keyMicPriorityApps     = "ZENDA_MIC_PRIORITY_APPS"
	keyDoryURL             = dory.KeyURL
	keyQuickPromptProvider = dory.KeyProvider
	keyQuickPromptModel    = dory.KeyModel
	keyQuickPromptEffort   = dory.KeyEffort
	keyQuickPromptProject  = dory.KeyProject
	keyQuickPromptShortcut = binds.QuickPromptShortcutKey
)

// Bounds of the interface font scale, in percent. 100 is the default size.
const (
	minUIFontScale = 80
	maxUIFontScale = 150
)

// Bounds of the low battery warning, in percent.
const (
	minBatteryWarning = 5
	maxBatteryWarning = 95
)

// editableSettings is the only set of keys the settings panel may write. Any
// other key is refused, so a bad caller cannot change unrelated settings such
// as DORLAB_API_KEY.
var editableSettings = map[string]bool{
	keyScreenshotDir:       true,
	keyGoogleClientID:      true,
	keyGoogleClientSecret:  true,
	keyGoogleCalendars:     true,
	keyWeatherLocation:     true,
	keyWeatherLat:          true,
	keyWeatherLon:          true,
	keyUIFontScale:         true,
	keyUIRounding:          true,
	keyWidgetSpotify:       true,
	keyWidgetDiscord:       true,
	keyBatteryWarning:      true,
	keyMicPriorityApps:     true,
	keyDoryURL:             true,
	keyQuickPromptProvider: true,
	keyQuickPromptModel:    true,
	keyQuickPromptEffort:   true,
	keyQuickPromptProject:  true,
	keyQuickPromptShortcut: true,
	stt.KeyLanguage:        true,
	stt.KeyPreload:         true,
	stt.KeyLiveText:        true,
	stt.KeyAudioDucking:    true,
	stt.KeyAudioVolume:     true,
	stt.KeyPasteMode:       true,
	stt.KeyTerminals:       true,
	clipboard.KeyEnabled:   true,
	clipboard.KeyMax:       true,
}

func configCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "config",
		Short: "Read and write the Zenda settings used by the settings panel",
	}
	cmd.AddCommand(configGetCmd(), configSetCmd(), configSecretCmd())
	return cmd
}

// configGetCmd prints the editable settings from the config file as JSON. The
// client secret is never printed; only whether it is set.
func configGetCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "get",
		Short: "Print the editable settings as JSON",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			// Secret moves any legacy value out before the file is read.
			secretConfigured := paths.Secret(keyGoogleClientSecret) != ""
			values, err := config.Load(paths.ConfigFile())
			if err != nil {
				return err
			}
			sttSettings := stt.LoadSettings(values)
			result := map[string]any{
				"values": map[string]string{
					keyScreenshotDir:       values[keyScreenshotDir],
					keyGoogleClientID:      values[keyGoogleClientID],
					keyGoogleCalendars:     values[keyGoogleCalendars],
					keyWeatherLocation:     values[keyWeatherLocation],
					keyWeatherLat:          values[keyWeatherLat],
					keyWeatherLon:          values[keyWeatherLon],
					keyUIFontScale:         values[keyUIFontScale],
					keyUIRounding:          values[keyUIRounding],
					keyWidgetSpotify:       values[keyWidgetSpotify],
					keyWidgetDiscord:       values[keyWidgetDiscord],
					keyBatteryWarning:      values[keyBatteryWarning],
					keyMicPriorityApps:     values[keyMicPriorityApps],
					keyDoryURL:             values[keyDoryURL],
					keyQuickPromptProvider: values[keyQuickPromptProvider],
					keyQuickPromptModel:    values[keyQuickPromptModel],
					keyQuickPromptEffort:   values[keyQuickPromptEffort],
					keyQuickPromptProject:  values[keyQuickPromptProject],
					keyQuickPromptShortcut: values[keyQuickPromptShortcut],
					clipboard.KeyEnabled:   values[clipboard.KeyEnabled],
					clipboard.KeyMax:       values[clipboard.KeyMax],
					stt.KeyPreload:         strconv.FormatBool(sttSettings.Preload),
					stt.KeyLiveText:        strconv.FormatBool(sttSettings.LiveText),
					stt.KeyAudioDucking:    strconv.FormatBool(sttSettings.AudioDucking),
					stt.KeyAudioVolume:     strconv.Itoa(sttSettings.AudioVolume),
					stt.KeyModel:           sttSettings.ModelID,
					stt.KeyLanguage:        sttSettings.Language,
					stt.KeyPasteMode:       string(sttSettings.PasteMode),
					stt.KeyShortcut:        sttSettings.Shortcut,
					stt.KeyTerminals:       strings.Join(sttSettings.Terminals, ","),
				},
				"googleClientSecretConfigured": secretConfigured,
				"embeddedGoogleClient":         googlecalendar.HasEmbeddedCredentials(),
				"defaultWeatherLocation":       defaultLocationName(),
			}
			return writeJSON(cmd, result)
		},
	}
}

// configSetCmd reads a JSON object from stdin, such as {"ZENDA_WEATHER_LAT":"39.4"}.
// Values go through stdin rather than arguments so that secrets never appear
// in the process list. An empty value removes the setting.
func configSetCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "set",
		Short: "Update settings from a JSON object on stdin",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			changes, err := readChanges(cmd.InOrStdin())
			if err != nil {
				return err
			}
			if err := saveChanges(changes); err != nil {
				return err
			}
			fmt.Fprintln(cmd.OutOrStdout(), "settings saved")
			return nil
		},
	}
}

// saveChanges stores secrets first, then writes the config file, where the
// same keys are removed so that an old value can never stay behind.
func saveChanges(changes map[string]string) error {
	store := paths.Secrets()
	for key, value := range changes {
		if secrets.IsSecret(key) {
			if err := store.Set(key, value); err != nil {
				return err
			}
			changes[key] = ""
		}
	}
	return config.Set(paths.ConfigFile(), changes)
}

// configSecretCmd stores one secret read from stdin, so that it never appears
// in the process list or the shell history. Empty input removes it.
func configSecretCmd() *cobra.Command {
	return &cobra.Command{
		Use:       "secret NAME",
		Short:     "Store a secret from stdin in the keyring",
		Args:      cobra.ExactArgs(1),
		ValidArgs: secrets.Names,
		RunE: func(cmd *cobra.Command, args []string) error {
			if !secrets.IsSecret(args[0]) {
				return fmt.Errorf("%s is not a secret; expected one of %s", args[0], strings.Join(secrets.Names, ", "))
			}
			data, err := io.ReadAll(io.LimitReader(cmd.InOrStdin(), 1<<16))
			if err != nil {
				return err
			}
			if err := saveChanges(map[string]string{args[0]: strings.TrimSpace(string(data))}); err != nil {
				return err
			}
			fmt.Fprintln(cmd.OutOrStdout(), "secret saved")
			return nil
		},
	}
}

// readChanges decodes one JSON object and stops reading after it. The caller
// may keep stdin open, so reading to EOF would block.
func readChanges(input io.Reader) (map[string]string, error) {
	var changes map[string]string
	if err := json.NewDecoder(io.LimitReader(input, 1<<16)).Decode(&changes); err != nil {
		return nil, fmt.Errorf("stdin must be a JSON object of string values: %w", err)
	}
	for key, value := range changes {
		if !editableSettings[key] {
			return nil, fmt.Errorf("%s cannot be changed from the settings panel", key)
		}
		if err := validateSetting(key, value); err != nil {
			return nil, err
		}
	}
	return changes, nil
}

func validateSetting(key, value string) error {
	switch key {
	case keyScreenshotDir:
		if value != "" && !filepath.IsAbs(value) && !strings.HasPrefix(value, "~/") {
			return fmt.Errorf("la ruta de capturas debe ser absoluta o empezar por ~/")
		}
		if strings.ContainsAny(value, "\x00\n\r") {
			return fmt.Errorf("ruta de capturas inválida")
		}
	case keyWeatherLat:
		return validateCoordinate(key, strings.TrimSpace(value), 90)
	case keyWeatherLon:
		return validateCoordinate(key, strings.TrimSpace(value), 180)
	case keyUIFontScale:
		return validateFontScale(strings.TrimSpace(value))
	case keyUIRounding:
		// Percentage of the default corner radius; empty restores 100.
		if value = strings.TrimSpace(value); value != "" {
			percent, err := strconv.Atoi(value)
			if err != nil || percent < 0 || percent > 100 {
				return fmt.Errorf("%s must be a whole number between 0 and 100", key)
			}
		}
	case keyBatteryWarning:
		if value != "" {
			percent, err := strconv.Atoi(value)
			if err != nil || percent < minBatteryWarning || percent > maxBatteryWarning {
				return fmt.Errorf("%s must be a whole number between %d and %d", key, minBatteryWarning, maxBatteryWarning)
			}
		}
	case stt.KeyPreload, stt.KeyAudioDucking, stt.KeyLiveText, keyWidgetSpotify, keyWidgetDiscord, clipboard.KeyEnabled:
		if value != "" && value != "true" && value != "false" {
			return fmt.Errorf("%s must be true or false", key)
		}
	case clipboard.KeyMax:
		if value != "" && !clipboard.ValidMax(value) {
			return fmt.Errorf("%s must be a whole number between 1 and %d", key, clipboard.LimitMax)
		}
	case stt.KeyAudioVolume:
		if value != "" {
			percent, err := strconv.Atoi(value)
			if err != nil || percent < 0 || percent > 100 {
				return fmt.Errorf("%s must be a whole number between 0 and 100", key)
			}
		}
	case stt.KeyPasteMode:
		if value != "" && value != string(stt.PasteDirect) && value != string(stt.PasteClipboard) {
			return fmt.Errorf("%s must be paste or clipboard", stt.KeyPasteMode)
		}
	case keyDoryURL:
		if value = strings.TrimSpace(value); value != "" {
			parsed, err := url.Parse(value)
			if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
				return fmt.Errorf("%s debe ser una URL http o https", keyDoryURL)
			}
		}
	case keyQuickPromptShortcut:
		if value = strings.TrimSpace(value); value != "" {
			if _, err := binds.NormalizeShortcut(value); err != nil {
				return fmt.Errorf("atajo del prompt rápido: %w", err)
			}
		}
	case keyQuickPromptProvider, keyQuickPromptModel, keyQuickPromptEffort, keyQuickPromptProject:
		if strings.ContainsAny(value, "\x00\n\r") {
			return fmt.Errorf("%s no puede contener saltos de línea", key)
		}
	}
	return nil
}

func validateCoordinate(key, value string, limit float64) error {
	if value == "" {
		return nil
	}
	number, err := strconv.ParseFloat(value, 64)
	if err != nil || number < -limit || number > limit {
		return fmt.Errorf("%s must be a number between -%g and %g", key, limit, limit)
	}
	return nil
}

// defaultLocationName names the capital used when no weather location is
// chosen, or "" when the system time zone has no known capital.
func defaultLocationName() string {
	if place, ok := location.Default(); ok {
		return place.Name
	}
	return ""
}

// validateFontScale accepts an empty value, which restores the default, or a
// whole percentage within the allowed range.
func validateFontScale(value string) error {
	if value == "" {
		return nil
	}
	percent, err := strconv.Atoi(value)
	if err != nil || percent < minUIFontScale || percent > maxUIFontScale {
		return fmt.Errorf("%s must be a whole number between %d and %d", keyUIFontScale, minUIFontScale, maxUIFontScale)
	}
	return nil
}
