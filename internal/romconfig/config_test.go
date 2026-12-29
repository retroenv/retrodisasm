package romconfig

import (
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/retroenv/retrogolib/assert"
)

func TestParse(t *testing.T) {
	cfg, err := Parse(strings.NewReader(`; annotations
[rom]
prg_crc32 = 00000000
[vectors]
nmi = VBlank
irq = $FFF0
[constants]
VideoControl = $2000 ; hardware
[variables]
Score = 0xC4
[labels]
$8000 = Start
[comments]
$8000 = Initialize; retain # and = in comments
[code]
$8000 = $8002
[data]
$8003 = $8005
`))
	assert.NoError(t, err)
	assert.Equal(t, uint32(0), *cfg.PRGCRC32)
	assert.Equal(t, "VBlank", cfg.Vectors[NMI].Name)
	assert.Equal(t, uint16(0xfff0), *cfg.Vectors[IRQ].Address)
	assert.Equal(t, "VideoControl", cfg.Constants[0x2000])
	assert.Equal(t, "Score", cfg.Variables[0xc4])
	assert.Equal(t, "Start", cfg.Labels[0x8000])
	assert.Equal(t, "Initialize; retain # and = in comments", cfg.Comments[0x8000])
	assert.Equal(t, []Range{
		{Start: 0x8000, End: 0x8002},
	}, cfg.Code)
	assert.Equal(t, []Range{
		{Start: 0x8003, End: 0x8005},
	}, cfg.Data)
}

func TestPresentation(t *testing.T) {
	cfg, err := Parse(strings.NewReader("[blank_lines]\n$8000=0\n$8001=8\n" +
		"[comments_before]\n$8000=Heading; # retained\\nNext\n" +
		"[symbol_groups]\nRegisters=Video, Audio\n[symbols]\nVideo=$2000\nAudio=$4000"))
	assert.NoError(t, err)
	assert.Equal(t, 0, cfg.BlankLines[0x8000])
	assert.Equal(t, 8, cfg.BlankLines[0x8001])
	assert.Equal(t, `Heading; # retained\nNext`, cfg.CommentsBefore[0x8000])
	assert.Equal(t, []SymbolGroup{
		{Heading: "Registers", Names: []string{"Video", "Audio"}},
	}, cfg.SymbolGroups)
	for _, input := range []string{
		"[blank_lines]\n$8000=-1", "[blank_lines]\n$8000=9", "[blank_lines]\n$8000=one",
		"[blank_lines]\n$8000=1\n0x8000=2", "[comments_before]\n$8000=a\n0x8000=b",
		"[symbol_groups]\nBad=Missing", "[symbols]\nA=1\n[symbol_groups]\nBad=A,A",
		"[symbol_groups]\nBad=Not a symbol", "[symbols]\nA=1\n[symbol_groups]\nBad=a",
	} {
		_, err := Parse(strings.NewReader(input))
		assert.Error(t, err)
	}
}

func TestParseInvalid(t *testing.T) {
	// Malformed entries and structured-section errors must never be silently ignored.
	for _, input := range []string{
		"name=value", "[unknown]", "[labels", "[labels]\nno equals",
		"[labels]\n$8000=", "[labels]\n$8000=bad name", "[labels]\n$10000=Start",
		"[labels]\n$8000=Start\n0x8000=Other", "[labels]\n$8000=Start\n$8001=Start",
		"[rom]\nprg_crc32=invalid", "[rom]\nprg_crc32=100000000", "[rom]\ncrc=0",
		"[vectors]\nother=Start", "[vectors]\nnmi=$10000", "[vectors]\nnmi=bad name",
		"[data]\n$8002=$8000", "[data]\n$8000=$8003\n[code]\n$8003=$8006",
		"[variables]\nScore=$C4\nOther=$C4", "[labels]\n$8000=Start\n$8000=Start",
	} {
		t.Run(input, func(t *testing.T) {
			cfg, err := Parse(strings.NewReader(input))
			assert.ErrorContains(t, err, "line ")
			assert.Nil(t, cfg)
		})
	}
}

func TestParseAddress(t *testing.T) {
	for _, value := range []string{"$2000", "0x2000", "8192", "08192", "  $2000  "} {
		address, err := parseAddress(value)
		assert.NoError(t, err)
		assert.Equal(t, uint16(8192), address)
	}
	for _, value := range []string{"", "-1", "$10000", "0x", "invalid"} {
		_, err := parseAddress(value)
		assert.Error(t, err)
	}
}

func TestValidateROM(t *testing.T) {
	prg := []byte{1, 2, 3}
	chr := []byte{4, 5}
	input := fmt.Sprintf("[rom]\nprg_crc32=%08X\nchr_crc32=%08X", crc32.ChecksumIEEE(prg), crc32.ChecksumIEEE(chr))
	cfg, err := Parse(strings.NewReader(input))
	assert.NoError(t, err)
	assert.NoError(t, cfg.ValidateROM(prg, chr))
	assert.ErrorContains(t, cfg.ValidateROM(nil, chr), "prg_crc32 mismatch")
	assert.ErrorContains(t, cfg.ValidateROM(prg, nil), "chr_crc32 mismatch")
}

func TestParseReadError(t *testing.T) {
	_, err := Parse(io.MultiReader(strings.NewReader("[labels]\n"), failedReader{}))
	assert.ErrorIs(t, err, io.ErrUnexpectedEOF)
}

func TestLibraryParserCompatibility(t *testing.T) {
	cfg, err := Parse(strings.NewReader("\uFEFF; profile\r\n[symbols] ; constants\r\n" +
		"SpriteTable=$8123\n[comments_before]\n$8000=Keep; # and \\n\n" +
		"[symbols]\nFrameCounter=$09\n[symbol_groups]\nZ group=SpriteTable\nA group=FrameCounter"))
	assert.NoError(t, err)
	assert.Equal(t, uint16(0x8123), cfg.Symbols["SpriteTable"])
	assert.Equal(t, uint16(9), cfg.Symbols["FrameCounter"])
	assert.Equal(t, `Keep; # and \n`, cfg.CommentsBefore[0x8000])
	assert.Equal(t, "Z group", cfg.SymbolGroups[0].Heading)
	assert.Equal(t, "A group", cfg.SymbolGroups[1].Heading)
	for _, input := range []string{
		"[Symbols]", "[rom]\nPRG_CRC32=00000000",
		"[symbols]\nName=1\n[symbols]\nName=2",
	} {
		_, err := Parse(strings.NewReader(input))
		assert.ErrorContains(t, err, "line ")
	}
}

func TestLoadMissing(t *testing.T) {
	_, err := Load(t.TempDir() + "/missing.ini")
	assert.True(t, errors.Is(err, os.ErrNotExist))
}

type failedReader struct{}

func (failedReader) Read(_ []byte) (int, error) {
	return 0, io.ErrUnexpectedEOF
}

const bankAnnotations = `
[labels]
$8000 = Fixed
4:$6000 = MenuStart
5:$6000 = CheatStart
[comments]
4:$6000 = Menu
[comments_before]
4:$6000 = Heading
[blank_lines]
4:$6000 = 2
[operands]
12:$8001 = MenuStart
[code]
4:$6000 = $60FF
[data]
$8100 = $81FF
4:$6100 = $6FFF
[bytes]
4:$6100 = 1, 2
[words]
4:$6110 = MenuStart
`

func TestParseBankAnnotations(t *testing.T) {
	cfg, err := Parse(strings.NewReader(bankAnnotations))
	assert.NoError(t, err)
	assert.Equal(t, map[uint16]string{0x8000: "Fixed"}, cfg.Labels)

	menu := cfg.Banks[4]
	assert.Equal(t, "MenuStart", menu.Labels[0x6000])
	assert.Equal(t, "Menu", menu.Comments[0x6000])
	assert.Equal(t, "Heading", menu.CommentsBefore[0x6000])
	assert.Equal(t, 2, menu.BlankLines[0x6000])
	assert.Equal(t, []Range{
		{Start: 0x6000, End: 0x60ff},
	}, menu.Code)
	assert.Equal(t, []Range{
		{Start: 0x6100, End: 0x6fff},
	}, menu.Data)
	assert.Equal(t, []string{"1", "2"}, menu.Bytes[0x6100].Expressions)
	assert.Equal(t, []string{"MenuStart"}, menu.Words[0x6110].Expressions)
	assert.Equal(t, []Range{
		{Start: 0x6000, End: 0x60ff},
		{Start: 0x6100, End: 0x6fff},
		{Start: 0x6000, End: 0x6000},
		{Start: 0x6100, End: 0x6100},
		{Start: 0x6110, End: 0x6110},
	}, menu.Spans())

	assert.Equal(t, "MenuStart", cfg.Banks[12].Operands[0x8001])
	assert.Equal(t, map[string]uint16{
		"MenuStart":  0x6000,
		"CheatStart": 0x6000,
	}, cfg.BankLabels())
}

func TestParseBankAnnotationsInvalid(t *testing.T) {
	for _, input := range []string{
		"[labels]\nx:$6000=A",
		"[labels]\n-1:$6000=A",
		"[labels]\n4:bad=A",
		"[labels]\n4:$6000=A\n5:$6000=A",
		"[labels]\n4:$6000=A\n4:0x6000=B",
		"[blank_lines]\n4:$6000=1\n4:0x6000=2",
		"[bytes]\n4:$6000=1\n4:0x6000=2",
		"[code]\n4:$6000=$6010\n[data]\n4:$6010=$6020",
		"[code]\n4:$6010=$6000",
		"[code]\n4:$6000=4:$6010",
		"[variables]\nA=4:$6000",
	} {
		_, err := Parse(strings.NewReader(input))
		assert.Error(t, err, input)
	}

	_, err := Parse(strings.NewReader("[code]\n4:$6000=$6010\n[data]\n5:$6000=$6010"))
	assert.NoError(t, err)
}

func TestConfigForMapping(t *testing.T) {
	cfg, err := Parse(strings.NewReader(bankAnnotations + "[labels]\n$6000 = Window\n"))
	assert.NoError(t, err)

	menu := cfg.ForMapping(func(address uint16) int {
		if address < 0x8000 {
			return 4
		}
		return 12
	})
	assert.Equal(t, map[uint16]string{
		0x6000: "MenuStart",
		0x8000: "Fixed",
	}, menu.Labels)
	assert.Equal(t, "MenuStart", menu.Operands[0x8001])
	assert.Equal(t, []Range{
		{Start: 0x8100, End: 0x81ff},
		{Start: 0x6100, End: 0x6fff},
	}, menu.Data)

	unmapped := cfg.ForMapping(mappedBank(-1))
	assert.Equal(t, "Window", unmapped.Labels[0x6000])
	assert.Empty(t, unmapped.Code)
	assert.Equal(t, "Window", cfg.Labels[0x6000], "the loaded annotations must not change")
}

func TestConfigForMappingOverlap(t *testing.T) {
	// A bank range used to cause an error. It must replace only the bytes that it covers.
	cfg, err := Parse(strings.NewReader(`[code]
$6000=$6010
4:$6020=$602F
[data]
$6020=$602F
4:$6002=$6004
4:$6010=$601F
`))
	assert.NoError(t, err)
	selected := cfg.ForMapping(mappedBank(4))
	assert.Equal(t, []Range{
		{Start: 0x6000, End: 0x6001},
		{Start: 0x6005, End: 0x600f},
		{Start: 0x6020, End: 0x602f},
	}, selected.Code)
	assert.Equal(t, []Range{
		{Start: 0x6002, End: 0x6004},
		{Start: 0x6010, End: 0x601f},
	}, selected.Data)

	other := cfg.ForMapping(mappedBank(5))
	assert.Equal(t, []Range{
		{Start: 0x6000, End: 0x6010},
	}, other.Code)
	assert.Equal(t, []Range{
		{Start: 0x6020, End: 0x602f},
	}, other.Data)
}

func TestRangeMapped(t *testing.T) {
	// A different bank in the middle invalidates the range even if the ends match.
	rng := Range{
		Start: 0x9fff,
		End:   0xffff,
	}
	assert.False(t, rng.Mapped(func(address uint16) bool {
		return address < 0xa000 || address >= 0xc000
	}))
	assert.True(t, rng.Mapped(func(uint16) bool {
		return true
	}))
}

func TestConfigHasRanges(t *testing.T) {
	for _, test := range []struct {
		input string
		want  bool
	}{
		{"[labels]\n1:$8000=Entry", false},
		{"[data]\n$8000=$8002", true},
		{"[code]\n1:$8000=$8002", true},
	} {
		cfg, err := Parse(strings.NewReader(test.input))
		assert.NoError(t, err)
		assert.Equal(t, test.want, cfg.HasRanges())
	}
}

func TestConfigCodeHint(t *testing.T) {
	cfg, err := Parse(strings.NewReader("[code]\n$6000=$6010\n[data]\n4:$6000=$6010\n5:$6020=$6020"))
	assert.NoError(t, err)
	for _, test := range []struct {
		bank    int
		address uint16
		code    bool
		data    bool
	}{
		{4, 0x6000, false, true},
		{5, 0x6010, true, false},
		{-1, 0x6000, true, false},
		{5, 0x6020, false, true},
		{4, 0x6020, false, false},
	} {
		code, data := cfg.CodeHint(test.bank, test.address)
		assert.Equal(t, test.code, code)
		assert.Equal(t, test.data, data)
	}
}

// mappedBank returns a mapping that selects the bank at each address.
func mappedBank(bank int) func(uint16) int {
	return func(uint16) int {
		return bank
	}
}
