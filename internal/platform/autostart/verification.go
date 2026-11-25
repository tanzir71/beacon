package autostart

import "github.com/tanzir71/beacon/internal/i18n"

func verifyEnabled(name any, status func() (bool, error)) error {
	enabled, err := status()
	if err != nil {
		return i18n.Errorf("platform.errorVerify", name, err)
	}
	if !enabled {
		return i18n.Errorf("platform.errorVerifyRegistrationWasCreatedButIsNotEnabled", name)
	}
	return nil
}
