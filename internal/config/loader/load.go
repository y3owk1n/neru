package loader

import (
	"maps"
	"os"
	"slices"

	"github.com/BurntSushi/toml"
	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/config"
	"github.com/y3owk1n/neru/v2/internal/derrors"
	"github.com/y3owk1n/neru/v2/internal/domain/parity"
)

// appConfigsKey is the per app table nested in [hotkeys]. The merge skips it.
const appConfigsKey = "app_configs"

// modesKey is the table of declared modes, [modes.<name>].
const modesKey = "modes"

// hotkeysKey is the key of each hotkey table. Keys in the tables read from the
// raw map aren't unknown keys.
const hotkeysKey = "hotkeys"

// LoadWithValidation turns a config file into the Config the daemon runs on.
// A rejection goes in the result, so the caller can run on the defaults and
// still report the error.
func (s *Service) LoadWithValidation(path string) *config.LoadResult {
	result := &config.LoadResult{
		Config:     s.baseConfig(),
		ConfigPath: path,
	}

	if s.locateConfigFile(result, path) {
		return result
	}

	// The hotkey merges below already add warnings.
	warnings := &config.Warnings{}

	raw, undecoded, decodeErr := s.decodeConfigFile(result.Config, result.ConfigPath)
	if decodeErr != nil {
		return refuse(result, decodeErr)
	}

	overridePath := overrideFileToLayer(result.ConfigPath)

	removedErr := refuseRemovedOptions(raw, overridePath)
	if removedErr != nil {
		return refuse(result, removedErr)
	}

	warnUnknownKeys(warnings, undecoded, result.Config)

	// The hotkey merges normalize Primary, so apply the override's Primary
	// first.
	if overridePath != "" {
		primaryErr := layerOverridePrimaryModifier(result.Config, overridePath)
		if primaryErr != nil {
			return refuse(result, primaryErr)
		}
	}

	globalErr := s.applyGlobalHotkeys(result.Config, raw, warnings)
	if globalErr != nil {
		return refuse(result, globalErr)
	}

	modeErr := s.applyModeHotkeys(result.Config, raw, warnings)
	if modeErr != nil {
		return refuse(result, modeErr)
	}

	if rejected := s.validateNestedHotkeys(
		raw,
		result.Config.General.PrimaryModifier,
	); rejected != nil {
		return rejected
	}

	if overridePath != "" {
		overrideErr := s.applyOverrideFile(result.Config, overridePath, warnings)
		if overrideErr != nil {
			return refuse(result, overrideErr)
		}
	}

	// Derive once, after the last layer. The written snapshot lets
	// `neru config set` derive again from scratch.
	written, deriveErr := derive(result.Config)
	if deriveErr != nil {
		return refuse(result, deriveErr)
	}

	result.Written = written

	// Inert words are checked against the files, so only keys the user wrote
	// warn. A platform with no column warns about nothing.
	writtenWords := writtenConfiguration(raw, overridePath)

	if platform, known := parity.Current(); known {
		result.Inert = warnInertWords(warnings, writtenWords, platform)
	}

	// Backend limits (X11, say) aren't a column, so they get their own warning
	// on the same list.
	if s.backendInert != nil {
		result.Inert = append(result.Inert,
			warnBackendInert(warnings, s.backendInert(result.Config, writtenWords))...)
	}

	// Validate the merged config, since an override can make a file setting
	// inert or fix it. The written snapshot lets a warning about a derived field
	// point at a line (config.WrittenConfig).
	validateErr := result.Config.ValidateWithWarnings(warnings, config.AsWritten(written))
	if validateErr != nil {
		wrapped := derrors.WrapConfigFailed(validateErr, "validate configuration")

		return refuse(result, wrapped)
	}

	result.Warnings = warnings.Messages()

	// Also logged, since a hot reload has no CLI to print to.
	for _, warning := range result.Warnings {
		s.logger.Warn("Configuration warning", zap.String("warning", warning))
	}

	s.logger.Debug("Configuration loaded", zap.String("path", result.ConfigPath))

	return result
}

// refuse returns the defaults and the error. A bad file is dropped whole.
func refuse(result *config.LoadResult, err error) *config.LoadResult {
	result.ValidationError = err
	result.Config = config.DefaultConfig()

	// DefaultConfigForDecoding is DefaultConfig before derivation.
	result.Written = config.DefaultConfigForDecoding()

	// Warnings and inert words were about the refused file.
	result.Warnings = nil
	result.Inert = nil

	return result
}

// baseConfig is the platform defaults with any WithDefaults hotkeys over them.
// Built fresh each load. Hotkeys.Bindings is toml:"-" and survives the decode,
// so a shared base would pile up bindings.
func (s *Service) baseConfig() *config.Config {
	base := config.PlatformDefaultConfig()

	if s.defaults == nil {
		return base
	}

	for key, actions := range s.defaults.Hotkeys.Bindings {
		if base.Hotkeys.Bindings == nil {
			base.Hotkeys.Bindings = make(map[string][]string, len(s.defaults.Hotkeys.Bindings))
		}

		base.Hotkeys.Bindings[key] = actions
	}

	return base
}

// locateConfigFile picks the file to read and reports whether the load is
// done. A missing file the user named is an error. A missing discovered file
// means defaults.
func (s *Service) locateConfigFile(result *config.LoadResult, path string) bool {
	explicit := path != ""
	if !explicit {
		result.ConfigPath = s.FindConfigFile()
	}

	if result.ConfigPath == "" {
		s.logger.Info("No config file specified or found, using default configuration")

		result.Config = config.DefaultConfig()
		result.Written = config.DefaultConfigForDecoding()

		return true
	}

	_, statErr := os.Stat(result.ConfigPath)
	if !os.IsNotExist(statErr) {
		return false
	}

	result.Config = config.DefaultConfig()
	result.Written = config.DefaultConfigForDecoding()

	if explicit {
		result.ValidationError = derrors.WrapConfigFailed(statErr, "config file not found")

		return true
	}

	s.logger.Info("Config file not found, using default configuration")

	// Don't report a discovered path that doesn't exist.
	result.ConfigPath = ""

	return true
}

// decodeConfigFile decodes the file into a raw map and into cfg, and returns
// the keys with no field. The hotkey tables are toml:"-" and merge from the raw
// map, since struct tags can't express their rules.
func (s *Service) decodeConfigFile(
	cfg *config.Config,
	path string,
) (map[string]any, []toml.Key, error) {
	var raw map[string]any

	_, rawErr := toml.DecodeFile(path, &raw)
	if rawErr != nil {
		return nil, nil, derrors.WrapConfigFailed(rawErr, "parse config file")
	}

	meta, typedErr := toml.DecodeFile(path, cfg)
	if typedErr != nil {
		return nil, nil, derrors.WrapConfigFailed(typedErr, "parse config file")
	}

	return raw, meta.Undecoded(), nil
}

// refuseRemovedOptions refuses either file when it sets an option v2 removed.
// The error names the override file, since `neru config set` wrote it.
func refuseRemovedOptions(raw map[string]any, overridePath string) error {
	err := config.RefuseRemoved(writtenPaths(raw, "")...)
	if err != nil {
		return err
	}

	err = config.RefuseRemoved(writtenPaths(nil, overridePath)...)
	if err != nil {
		return derrors.WrapConfigFailed(err, "read of override file "+overridePath)
	}

	return nil
}

func writtenPaths(raw map[string]any, overridePath string) []string {
	return slices.Collect(maps.Keys(writtenConfiguration(raw, overridePath).Options))
}

// warnUnknownKeys warns about each key no option reads (ADR 0002). An unknown
// table warns once. That relies on the decoder listing a table before its
// keys.
func warnUnknownKeys(warnings *config.Warnings, undecoded []toml.Key, cfg *config.Config) {
	var reported []toml.Key

	for _, key := range undecoded {
		if readsHotkeyTable(key, cfg) {
			continue
		}

		if slices.ContainsFunc(reported, func(table toml.Key) bool {
			return len(table) < len(key) && slices.Equal(table, key[:len(table)])
		}) {
			continue
		}

		reported = append(reported, key)
		warnings.Addf("%s: not a Neru option, so it does nothing", key)
	}
}

// readsHotkeyTable reports whether key is in a hotkey table read from the raw
// map: [hotkeys], [<mode>.hotkeys] or [modes.<name>.hotkeys]. Any other hotkeys
// table, such as [general.hotkeys], is unknown.
func readsHotkeyTable(key toml.Key, cfg *config.Config) bool {
	switch {
	case key[0] == hotkeysKey:
		return true
	case len(key) >= 3 && key[0] == modesKey && key[2] == hotkeysKey:
		return true
	case len(key) >= 2 && key[1] == hotkeysKey:
		return slices.ContainsFunc(modeHotkeyTargets(cfg), func(target modeHotkeyTarget) bool {
			return target.modeKey == key[0]
		})
	default:
		return false
	}
}

// applyGlobalHotkeys merges [hotkeys] over the default bindings. The disable
// sentinel removes a default. An empty [hotkeys] removes all of them, for
// users who bind keys in skhd and the like.
func (s *Service) applyGlobalHotkeys(
	cfg *config.Config,
	raw map[string]any,
	warnings *config.Warnings,
) error {
	hot, present := raw["hotkeys"]
	if !present {
		return nil
	}

	hotMap, isTable := hot.(map[string]any)
	if !isTable {
		return derrors.Newf(
			derrors.CodeInvalidConfig,
			"[hotkeys] must be a TOML table, got %T",
			hot,
		)
	}

	if len(hotMap) == 0 {
		cfg.Hotkeys.Bindings = map[string][]string{}

		return nil
	}

	duplicateErr := validateRawHotkeyTable("hotkeys", hotMap, cfg.General.PrimaryModifier)
	if duplicateErr != nil {
		return duplicateErr
	}

	parsed := parseGlobalHotkeyTable(hotMap)

	// Copied before rebound launchers drop their defaults, so disabling one of
	// those chords still finds a default.
	defaults := maps.Clone(cfg.Hotkeys.Bindings)

	replaceReboundLaunchers(cfg.Hotkeys.Bindings, parsed)

	return s.mergeGlobalHotkeys(
		cfg.Hotkeys.Bindings,
		defaults,
		hotMap,
		parsed,
		cfg.General.PrimaryModifier,
		warnings,
	)
}

// parseGlobalHotkeyTable reads each entry's actions. Entries that don't parse
// are skipped and the merge reports them.
func parseGlobalHotkeyTable(hotMap map[string]any) map[string][]string {
	parsed := make(map[string][]string, len(hotMap))

	for key, value := range hotMap {
		if key == appConfigsKey {
			continue
		}

		actions, err := parseRawHotkeyActions("hotkeys."+key, value)
		if err != nil {
			continue
		}

		parsed[key] = actions
	}

	return parsed
}

// replaceReboundLaunchers drops the default binding of any built in mode the
// user rebound, so the old chord stops working.
func replaceReboundLaunchers(bindings map[string][]string, parsed map[string][]string) {
	rebound := make(map[string]struct{})

	for _, actions := range parsed {
		if len(actions) == 1 && actions[0] == config.DisabledSentinel {
			continue
		}

		if action, isBuiltIn := isBuiltInGlobalModeAction(actions); isBuiltIn {
			rebound[action] = struct{}{}
		}
	}

	for action := range rebound {
		removeBindingsForSingleAction(bindings, action)
	}
}

// mergeGlobalHotkeys lays the user's entries over the defaults.
func (s *Service) mergeGlobalHotkeys(
	bindings map[string][]string,
	defaults map[string][]string,
	hotMap map[string]any,
	parsed map[string][]string,
	primary config.PrimaryModifierConfig,
	warnings *config.Warnings,
) error {
	for key, value := range hotMap {
		if key == appConfigsKey {
			continue
		}

		// The default with the same normalized chord, so "Primary+Shift+g"
		// replaces "Primary+Shift+G".
		canonicalKey := config.FindNormalizedMapKey(bindings, key, primary)

		actions, parsedOk := parsed[key]
		if !parsedOk {
			return derrors.Newf(
				derrors.CodeInvalidConfig,
				"hotkeys.%s must be a string or array of strings, got %T",
				key,
				value,
			)
		}

		if len(actions) == 0 {
			return derrors.Newf(derrors.CodeInvalidConfig, "hotkeys.%s must not be empty", key)
		}

		if len(actions) == 1 && actions[0] == config.DisabledSentinel {
			if _, exists := defaults[config.FindNormalizedMapKey(defaults, key, primary)]; !exists {
				warnings.Addf("hotkeys.%s: __disabled__ has no default binding to disable", key)
			}

			delete(bindings, canonicalKey)

			continue
		}

		// Remove the default's casing before inserting under the user's.
		delete(bindings, canonicalKey)

		bindings[key] = actions
	}

	return nil
}

// modeHotkeyTarget pairs a mode's config name with the bindings it merges into.
type modeHotkeyTarget struct {
	modeKey string
	dest    *map[string]config.StringOrStringArray
	// primary resolves Primary in this config's keys.
	primary config.PrimaryModifierConfig
}

// modeHotkeyTargets lists every mode that has its own hotkey table.
func modeHotkeyTargets(cfg *config.Config) []modeHotkeyTarget {
	sections := cfg.ModeSections()
	targets := make([]modeHotkeyTarget, 0, len(sections))

	for _, section := range sections {
		targets = append(
			targets,
			modeHotkeyTarget{section.Name, section.Hotkeys, cfg.General.PrimaryModifier},
		)
	}

	return targets
}

// applyModeHotkeys merges each [<mode>.hotkeys] over that mode's defaults, by
// the global table's rules. The fields are toml:"-" (the encoder keeps single
// action entries as strings) and are read from the raw map.
func (s *Service) applyModeHotkeys(
	cfg *config.Config,
	raw map[string]any,
	warnings *config.Warnings,
) error {
	for _, target := range modeHotkeyTargets(cfg) {
		modeRaw, isTable := raw[target.modeKey].(map[string]any)
		if !isTable {
			continue
		}

		applyErr := s.applyModeHotkeyTable(target, modeRaw, warnings)
		if applyErr != nil {
			return applyErr
		}
	}

	return s.applyCustomModeHotkeys(cfg, raw, warnings)
}

// applyCustomModeHotkeys gives each declared mode the default Escape binding
// with its [modes.<name>.hotkeys] merged over it.
//
// It walks cfg.Modes, so a mode with no hotkeys table still gets the default.
// It runs for the config file, then for the override file, which merges over
// tables already set.
func (s *Service) applyCustomModeHotkeys(
	cfg *config.Config,
	raw map[string]any,
	warnings *config.Warnings,
) error {
	modesRaw, _ := raw[modesKey].(map[string]any)

	for name, mode := range cfg.Modes {
		hotkeys := mode.Hotkeys
		if hotkeys == nil {
			hotkeys = config.DefaultCustomModeHotkeys()
		}

		target := modeHotkeyTarget{
			modeKey: modesKey + "." + name,
			dest:    &hotkeys,
			primary: cfg.General.PrimaryModifier,
		}

		if modeRaw, isTable := modesRaw[name].(map[string]any); isTable {
			applyErr := s.applyModeHotkeyTable(target, modeRaw, warnings)
			if applyErr != nil {
				return applyErr
			}
		}

		mode.Hotkeys = hotkeys
		cfg.Modes[name] = mode
	}

	return nil
}

// applyModeHotkeyTable merges one mode's raw "hotkeys" table over its
// defaults. A missing table keeps them. An empty one clears them.
func (s *Service) applyModeHotkeyTable(
	target modeHotkeyTarget,
	modeRaw map[string]any,
	warnings *config.Warnings,
) error {
	table, isTable := modeRaw["hotkeys"].(map[string]any)
	if !isTable {
		return nil
	}

	if len(table) == 0 {
		*target.dest = make(map[string]config.StringOrStringArray)

		return nil
	}

	duplicateErr := validateRawHotkeyTable(target.modeKey+".hotkeys", table, target.primary)
	if duplicateErr != nil {
		return duplicateErr
	}

	return s.mergeModeHotkeys(target, table, warnings)
}

// mergeModeHotkeys lays one mode's entries over its defaults.
func (s *Service) mergeModeHotkeys(
	target modeHotkeyTarget,
	table map[string]any,
	warnings *config.Warnings,
) error {
	for key, value := range table {
		var actions config.StringOrStringArray

		unmarshalErr := actions.UnmarshalTOML(value)
		if unmarshalErr != nil {
			return derrors.Newf(
				derrors.CodeInvalidConfig,
				"%s.hotkeys.%s: %v",
				target.modeKey,
				key,
				unmarshalErr,
			)
		}

		// The default that normalizes the same, so "escape" replaces "Escape".
		canonicalKey := config.FindNormalizedMapKey(*target.dest, key, target.primary)

		if len(actions) == 1 && actions[0] == config.DisabledSentinel {
			if _, exists := (*target.dest)[canonicalKey]; !exists {
				warnings.Addf(
					"%s.hotkeys.%s: __disabled__ has no default binding to disable",
					target.modeKey,
					key,
				)
			}

			delete(*target.dest, canonicalKey)

			continue
		}

		// Remove the default's casing before inserting under the user's.
		delete(*target.dest, canonicalKey)

		(*target.dest)[key] = actions
	}

	return nil
}

// validateNestedHotkeys refuses two entries that normalize to the same chord
// in any [[app_configs]] hotkey table, top level or per mode.
func (s *Service) validateNestedHotkeys(
	raw map[string]any,
	primary config.PrimaryModifierConfig,
) *config.LoadResult {
	if result := validateAppConfigsHotkeys(appConfigsKey, raw, primary); result != nil {
		return result
	}

	// An empty config is enough for section names.
	for _, section := range new(config.Config).ModeSections() {
		if section.AppConfigs == nil {
			continue
		}

		modeKey := section.Name

		modeRaw, isTable := raw[modeKey].(map[string]any)
		if !isTable {
			continue
		}

		if result := validateAppConfigsHotkeys(modeKey, modeRaw, primary); result != nil {
			return result
		}
	}

	modesRaw, _ := raw[modesKey].(map[string]any)
	for name, modeAny := range modesRaw {
		modeRaw, isTable := modeAny.(map[string]any)
		if !isTable {
			continue
		}

		if result := validateAppConfigsHotkeys(
			modesKey+"."+name,
			modeRaw,
			primary,
		); result != nil {
			return result
		}
	}

	return nil
}

// overrideFileToLayer returns the file `neru config set` writes, or "" if it
// doesn't exist yet.
func overrideFileToLayer(configPath string) string {
	overridePath := OverridePath(configPath)
	if overridePath == "" {
		return ""
	}

	overrideStat, statErr := os.Stat(overridePath)

	layerable := statErr == nil && !overrideStat.IsDir()
	if !layerable {
		return ""
	}

	return overridePath
}

// layerOverridePrimaryModifier applies the override file's
// general.primary_modifier entries to cfg. Unnamed entries stay.
func layerOverridePrimaryModifier(cfg *config.Config, overridePath string) error {
	var layer struct {
		General struct {
			PrimaryModifier config.PrimaryModifierConfig `toml:"primary_modifier"`
		} `toml:"general"`
	}

	layer.General.PrimaryModifier = cfg.General.PrimaryModifier

	_, decodeErr := toml.DecodeFile(overridePath, &layer)
	if decodeErr != nil {
		return derrors.WrapConfigFailed(decodeErr, "parse of override file "+overridePath)
	}

	cfg.General.PrimaryModifier = layer.General.PrimaryModifier

	return nil
}

// applyOverrideFile layers the `neru config set` file over cfg so runtime
// changes survive a restart. It only decodes. The caller derives and
// validates.
func (s *Service) applyOverrideFile(
	cfg *config.Config,
	overridePath string,
	warnings *config.Warnings,
) error {
	s.logger.Debug("Loading config overrides", zap.String("path", overridePath))

	// The typed decode replaces each declared mode the override names, losing
	// its toml:"-" hotkey table. Save the tables to restore after.
	kept := make(map[string]map[string]config.StringOrStringArray, len(cfg.Modes))
	for name, mode := range cfg.Modes {
		kept[name] = mode.Hotkeys
	}

	_, decodeErr := toml.DecodeFile(overridePath, cfg)
	if decodeErr != nil {
		return derrors.WrapConfigFailed(decodeErr, "parse of override file "+overridePath)
	}

	// Restore them, then merge the override's tables from the raw decode.
	for name, hotkeys := range kept {
		if mode, declared := cfg.Modes[name]; declared {
			mode.Hotkeys = hotkeys
			cfg.Modes[name] = mode
		}
	}

	var raw map[string]any

	_, rawErr := toml.DecodeFile(overridePath, &raw)
	if rawErr != nil {
		return derrors.WrapConfigFailed(rawErr, "parse config override file")
	}

	return s.applyCustomModeHotkeys(cfg, raw, warnings)
}
