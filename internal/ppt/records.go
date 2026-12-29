package ppt

import "github.com/b0r1ssh/kells/internal/msbin"

// record is a record of the PowerPoint Document stream: an OfficeArt
// record, whose header the two formats share.
type record = msbin.Record

// readRecord returns the record at off of b and where it ends; false when
// b holds no record there.
func readRecord(b []byte, off int) (record, int, bool) { return msbin.ReadRecord(b, off) }

// childInstance returns the first record of type typ and instance inst
// the container r holds.
func childInstance(r record, typ, inst uint16) (record, bool) {
	for _, c := range r.Children() {
		if c.Type == typ && c.Instance == inst {
			return c, true
		}
	}
	return record{}, false
}

// The types of the records read ([MS-PPT] 2.13.24).
const (
	rtDocument                = 0x03E8
	rtDocumentAtom            = 0x03E9
	rtSlide                   = 0x03EE
	rtSlideAtom               = 0x03EF
	rtNotes                   = 0x03F0
	rtNotesAtom               = 0x03F1
	rtEnvironment             = 0x03F2
	rtSlidePersistAtom        = 0x03F3
	rtMainMaster              = 0x03F8
	rtSlideShowSlideInfoAtom  = 0x03F9
	rtExternalObjectList      = 0x0409
	rtDrawingGroup            = 0x040B
	rtDrawing                 = 0x040C
	rtRoundTripTheme          = 0x040E
	rtRoundTripColorMap       = 0x040F
	rtRoundTripHFPlaceholder  = 0x0420
	rtRoundTripTableStyles    = 0x0428
	rtDocInfoList             = 0x07D0
	rtFontCollection          = 0x07D5
	rtColorSchemeAtom         = 0x07F0
	rtBlipCollection9         = 0x07F8
	rtBlipEntityAtom          = 0x07F9
	rtExObjRefAtom            = 0x0BC1
	rtPlaceholderAtom         = 0x0BC3
	rtOutlineTextRefAtom      = 0x0F9E
	rtTextHeaderAtom          = 0x0F9F
	rtTextCharsAtom           = 0x0FA0
	rtStyleTextPropAtom       = 0x0FA1
	rtTxMasterStyleAtom       = 0x0FA3
	rtTextCFExceptionAtom     = 0x0FA4
	rtTextPFExceptionAtom     = 0x0FA5
	rtTextRulerAtom           = 0x0FA6
	rtTextBytesAtom           = 0x0FA8
	rtTextSpecialInfoAtom     = 0x0FAA
	rtStyleTextProp9Atom      = 0x0FAC
	rtTxMasterStyle9Atom      = 0x0FAD
	rtOutlineTextProps9       = 0x0FAE
	rtOutlineTextPropsHeader  = 0x0FAF
	rtFontEntityAtom          = 0x0FB7
	rtCString                 = 0x0FBA
	rtExternalHyperlinkAtom   = 0x0FD3
	rtExternalHyperlink       = 0x0FD7
	rtSlideNumberMetaCharAtom = 0x0FD8
	rtHeadersFooters          = 0x0FD9
	rtHeadersFootersAtom      = 0x0FDA
	rtTextInteractiveInfoAtom = 0x0FDF
	rtSlideListWithText       = 0x0FF0
	rtInteractiveInfo         = 0x0FF2
	rtInteractiveInfoAtom     = 0x0FF3
	rtUserEditAtom            = 0x0FF5
	rtCurrentUserAtom         = 0x0FF6
	rtDateTimeMetaCharAtom    = 0x0FF7
	rtGenericDateMetaCharAtom = 0x0FF8
	rtHeaderMetaCharAtom      = 0x0FF9
	rtFooterMetaCharAtom      = 0x0FFA
	rtRTFDateTimeMetaCharAtom = 0x1015
	rtProgTags                = 0x1388
	rtBinaryTagDataBlob       = 0x138B
	rtPersistDirectoryAtom    = 0x1772
	rtCryptSession10Container = 0x2F14
)
