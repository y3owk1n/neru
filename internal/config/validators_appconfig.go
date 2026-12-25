package config

import (
	"fmt"
	"strings"

	"github.com/y3owk1n/neru/v2/internal/derrors"
	"github.com/y3owk1n/neru/v2/internal/domain"
)

// AppConfigFieldValidator checks the per mode fields of one AppConfig. It runs
// after the common checks pass.
type AppConfigFieldValidator func(idx int, appConfig *AppConfig) error

// validateAppConfigsWithCallback validates per app configs, then runs
// fieldValidator on each if set.
func validateAppConfigsWithCallback(
	modeName string,
	appConfigs []AppConfig,
	fieldValidator AppConfigFieldValidator,
) error {
	seen := make(map[string]struct{}, len(appConfigs))
	for idx, appConfig := range appConfigs {
		if strings.TrimSpace(appConfig.BundleID) == "" {
			return derrors.Newf(
				derrors.CodeInvalidConfig,
				"%s.app_configs[%d].bundle_id cannot be empty",
				modeName, idx,
			)
		}

		lowerID := strings.ToLower(strings.TrimSpace(appConfig.BundleID))
		if _, ok := seen[lowerID]; ok {
			return derrors.Newf(
				derrors.CodeInvalidConfig,
				"duplicate %s.app_configs bundle_id: %s",
				modeName, appConfig.BundleID,
			)
		}

		seen[lowerID] = struct{}{}

		err := validateHotkeyTable(
			fmt.Sprintf("%s.app_configs[%d].hotkeys", modeName, idx),
			appConfig.Hotkeys,
		)
		if err != nil {
			return err
		}

		if fieldValidator != nil {
			err = fieldValidator(idx, &appConfig)
			if err != nil {
				return err
			}
		}
	}

	return nil
}

// rejectScrollFields returns a validator that refuses the scroll fields, for
// every mode but scroll.
func rejectScrollFields(modeName string) AppConfigFieldValidator {
	return func(idx int, appConfig *AppConfig) error {
		if appConfig.ScrollStep != nil {
			return derrors.Newf(
				derrors.CodeInvalidConfig,
				"%s.app_configs[%d].scroll_step is only valid for scroll mode",
				modeName, idx,
			)
		}

		if appConfig.ScrollStepHalf != nil {
			return derrors.Newf(
				derrors.CodeInvalidConfig,
				"%s.app_configs[%d].scroll_step_half is only valid for scroll mode",
				modeName, idx,
			)
		}

		if appConfig.ScrollStepFull != nil {
			return derrors.Newf(
				derrors.CodeInvalidConfig,
				"%s.app_configs[%d].scroll_step_full is only valid for scroll mode",
				modeName, idx,
			)
		}

		return nil
	}
}

// rejectHintsFields returns a validator that refuses the hints fields, for
// every mode but hints.
func rejectHintsFields(modeName string) AppConfigFieldValidator {
	return func(idx int, appConfig *AppConfig) error {
		if len(appConfig.AdditionalClickable) > 0 {
			return derrors.Newf(
				derrors.CodeInvalidConfig,
				"%s.app_configs[%d].additional_clickable_roles is only valid for hints mode",
				modeName, idx,
			)
		}

		if appConfig.IgnoreClickableCheck != nil && *appConfig.IgnoreClickableCheck {
			return derrors.Newf(
				derrors.CodeInvalidConfig,
				"%s.app_configs[%d].ignore_clickable_check is only valid for hints mode",
				modeName, idx,
			)
		}

		if appConfig.VisibleCheckEnabled != nil && *appConfig.VisibleCheckEnabled {
			return derrors.Newf(
				derrors.CodeInvalidConfig,
				"%s.app_configs[%d].visible_check_enabled is only valid for hints mode",
				modeName, idx,
			)
		}

		return rejectSelectWith(modeName)(idx, appConfig)
	}
}

// rejectSelectWith returns a validator that refuses select_with, which only
// hints reads.
func rejectSelectWith(modeName string) AppConfigFieldValidator {
	return func(idx int, appConfig *AppConfig) error {
		if len(appConfig.SelectWith) > 0 {
			return derrors.Newf(
				derrors.CodeInvalidConfig,
				"%s.app_configs[%d].select_with is only valid for hints mode",
				modeName, idx,
			)
		}

		return nil
	}
}

// rejectModeSpecificFields returns a validator that refuses both the scroll and
// the hints fields.
func rejectModeSpecificFields(modeName string) AppConfigFieldValidator {
	return func(idx int, appConfig *AppConfig) error {
		err := rejectScrollFields(modeName)(idx, appConfig)
		if err != nil {
			return err
		}

		return rejectHintsFields(modeName)(idx, appConfig)
	}
}

// validateScrollAppConfigs validates per app scroll config.
func validateScrollAppConfigs(modeName string, appConfigs []AppConfig) error {
	scrollFieldValidator := func(idx int, appConfig *AppConfig) error {
		err := rejectHintsFields(modeName)(idx, appConfig)
		if err != nil {
			return err
		}

		if appConfig.ScrollStep != nil {
			err := validateMinValue(
				*appConfig.ScrollStep,
				1,
				fmt.Sprintf("%s.app_configs[%d].scroll_step", modeName, idx),
			)
			if err != nil {
				return err
			}
		}

		if appConfig.ScrollStepHalf != nil {
			err := validateMinValue(
				*appConfig.ScrollStepHalf,
				1,
				fmt.Sprintf("%s.app_configs[%d].scroll_step_half", modeName, idx),
			)
			if err != nil {
				return err
			}
		}

		if appConfig.ScrollStepFull != nil {
			err := validateMinValue(
				*appConfig.ScrollStepFull,
				1,
				fmt.Sprintf("%s.app_configs[%d].scroll_step_full", modeName, idx),
			)
			if err != nil {
				return err
			}
		}

		return nil
	}

	return validateAppConfigsWithCallback(modeName, appConfigs, scrollFieldValidator)
}

// validateHotkeysAppConfigs validates per app global hotkey config.
func validateHotkeysAppConfigs(modeName string, appConfigs []AppConfig) error {
	return validateAppConfigsWithCallback(modeName, appConfigs, rejectSelectWith(modeName))
}

// ValidateAppConfigs validates per app hints config.
func (c *Config) ValidateAppConfigs() error {
	return validateAppConfigsWithCallback(
		"hints",
		c.Hints.AppConfigs,
		func(idx int, appConfig *AppConfig) error {
			err := rejectScrollFields("hints")(idx, appConfig)
			if err != nil {
				return err
			}

			switch appConfig.Strategy {
			case domain.StrategyAXTree, domain.StrategyVision, domain.StrategyContour,
				domain.StrategySegment, "":
			default:
				return derrors.Newf(
					derrors.CodeInvalidConfig,
					"hints.app_configs[%d].strategy must be %q, %q, %q, or %q",
					idx, domain.StrategyAXTree, domain.StrategyVision, domain.StrategyContour,
					domain.StrategySegment,
				)
			}

			switch appConfig.CaptureScope {
			case domain.CaptureScopeWindow, domain.CaptureScopeScreen, "":
			default:
				return derrors.Newf(
					derrors.CodeInvalidConfig,
					"hints.app_configs[%d].capture_scope must be %q or %q",
					idx, domain.CaptureScopeWindow, domain.CaptureScopeScreen,
				)
			}

			switch appConfig.LabelDirection {
			case domain.LabelDirectionReverse, domain.LabelDirectionNormal, "":
			default:
				return derrors.Newf(
					derrors.CodeInvalidConfig,
					"hints.app_configs[%d].label_direction must be %q or %q",
					idx, domain.LabelDirectionReverse, domain.LabelDirectionNormal,
				)
			}

			return nil
		},
	)
}
