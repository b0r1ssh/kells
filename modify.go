package kells

import (
	"fmt"

	"github.com/b0r1ssh/kells/internal/crypt/protect"
	"github.com/b0r1ssh/kells/internal/model"
)

// modifyPassword returns the hashes files keep of password, asked before
// they are changed: none for an empty password.
func modifyPassword(password string) ([]model.PasswordHash, error) {
	if password == "" {
		return nil, nil
	}
	hs, err := protect.New(password)
	if err != nil {
		return nil, fmt.Errorf("kells: hashing the password: %w", err)
	}
	return hs, nil
}

// SetModifyPassword sets the password office suites ask before they let
// the document be changed: without it, Word and LibreOffice open it
// read-only. The file keeps only a hash of the password, in the form of
// each format, which kells does not check: the document keeps it when
// saved in another format. An empty password removes the protection.
// Unlike SetPassword, it encrypts nothing. It fails where Go cannot hash
// the password, in its FIPS 140-only mode, which refuses the SHA-1 of the
// hash of LibreOffice.
func (d *Document) SetModifyPassword(password string) error {
	hs, err := modifyPassword(password)
	if err != nil {
		return err
	}
	d.model.ModifyPassword = hs
	return nil
}

// HasModifyPassword reports whether office suites ask a password before
// they let the document be changed. A document read from a file that asks
// one keeps it when saved in a format of the same family, but not in
// another, whose hash differs, unless SetModifyPassword sets it again.
func (d *Document) HasModifyPassword() bool { return len(d.model.ModifyPassword) > 0 }

// SetModifyPassword sets the password office suites ask before they let
// the presentation be changed: without it, PowerPoint and LibreOffice open
// it read-only. The file keeps only a hash of the password, in the form of
// each format, which kells does not check: the presentation keeps it when
// saved in another format. An empty password removes the protection.
// Unlike SetPassword, it encrypts nothing. It fails where Go cannot hash
// the password, in its FIPS 140-only mode, which refuses the SHA-1 of the
// hash of LibreOffice.
func (pres *Presentation) SetModifyPassword(password string) error {
	hs, err := modifyPassword(password)
	if err != nil {
		return err
	}
	pres.model.ModifyPassword = hs
	return nil
}

// HasModifyPassword reports whether office suites ask a password before
// they let the presentation be changed. A presentation read from a file
// that asks one keeps it when saved in a format of the same family, but
// not in another, whose hash differs, unless SetModifyPassword sets it
// again.
func (pres *Presentation) HasModifyPassword() bool { return len(pres.model.ModifyPassword) > 0 }

// SetModifyPassword sets the password office suites ask before they let
// the workbook be changed: without it, Excel and LibreOffice open it
// read-only. The file keeps only a hash of the password, in the form of
// each format, which kells does not check: the workbook keeps it when
// saved in another format. An empty password removes the protection.
// Unlike SetPassword, it encrypts nothing. It fails where Go cannot hash
// the password, in its FIPS 140-only mode, which refuses the SHA-1 of the
// hash of LibreOffice.
func (wb *Workbook) SetModifyPassword(password string) error {
	hs, err := modifyPassword(password)
	if err != nil {
		return err
	}
	wb.model.ModifyPassword = hs
	return nil
}

// HasModifyPassword reports whether office suites ask a password before
// they let the workbook be changed. A workbook read from a file that asks
// one keeps it when saved in a format of the same family, but not in
// another, whose hash differs, unless SetModifyPassword sets it again.
func (wb *Workbook) HasModifyPassword() bool { return len(wb.model.ModifyPassword) > 0 }
