package main

import (
	"debug/elf"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"tetra_language/internal/strictjson"
)

type selectedObject struct {
	Ordinal int    `json:"ordinal"`
	Name    string `json:"name"`
	SHA256  string `json:"sha256"`
	Code    bool   `json:"code"`
	SHSTK   bool   `json:"shstk"`
}

type imageClosure struct {
	Schema          string           `json:"schema"`
	ELFPath         string           `json:"elf_path"`
	ELFSHA256       string           `json:"elf_sha256"`
	ELFType         string           `json:"elf_type"`
	HasInterp       bool             `json:"has_interp"`
	DynamicTags     []string         `json:"dynamic_tags"`
	SelectedObjects []selectedObject `json:"selected_objects"`
	RelinkNote      string           `json:"relink_note"`
	Status          string           `json:"status"`
}

type relinkObservation struct {
	CleanRoot             string `json:"clean_root"`
	SourceSHA256          string `json:"source_sha256"`
	ObjectSHA256          string `json:"object_sha256"`
	NoteSHA256            string `json:"note_sha256"`
	LinkMapRowSHA256      string `json:"link_map_row_sha256"`
	ImageSHA256           string `json:"image_sha256"`
	TextSHA256            string `json:"text_sha256"`
	ExecutableRelocSHA256 string `json:"executable_relocations_sha256"`
	RuntimeOutputSHA256   string `json:"runtime_output_sha256"`
	PropertyNoteSHA256    string `json:"property_note_sha256"`
	RelinkNote            string `json:"relink_note"`
	PriorArtifactCount    int    `json:"prior_artifact_count"`
	NamedSourceOpened     bool   `json:"named_source_opened"`
}

type relinkProof struct {
	Schema              string            `json:"schema"`
	TaskID              string            `json:"task_id"`
	ClaimScope          string            `json:"claim_scope"`
	Baseline            relinkObservation `json:"baseline"`
	Mutation            relinkObservation `json:"mutation"`
	ChangedFields       []string          `json:"changed_fields"`
	SemanticFieldsEqual bool              `json:"semantic_fields_equal"`
	Status              string            `json:"status"`
	Promotable          bool              `json:"promotable"`
	Authority           string            `json:"authority"`
	NextPhase           string            `json:"next_phase,omitempty"`
}

type validatorOptions struct {
	Closure string
	Proof   string
	ELF     string
}

func validateImageClosure(closure imageClosure) error {
	if closure.ELFType != "ET_DYN" || closure.HasInterp {
		return errors.New("broker image is not an interpreter-free static PIE")
	}
	for _, tag := range closure.DynamicTags {
		switch tag {
		case "DT_NEEDED", "DT_RPATH", "DT_RUNPATH", "DT_AUDIT", "DT_DEPAUDIT",
			"DT_FILTER", "DT_AUXILIARY":
			return fmt.Errorf("forbidden dynamic tag %s", tag)
		}
	}
	if len(closure.SelectedObjects) == 0 {
		return errors.New("selected-object closure is empty")
	}
	seen := map[string]bool{}
	for index, object := range closure.SelectedObjects {
		if object.Ordinal != index || object.Name == "" || !digest(object.SHA256) ||
			seen[object.Name] {
			return errors.New("selected-object closure is not ordered and unique")
		}
		seen[object.Name] = true
		if object.Code && !object.SHSTK {
			return fmt.Errorf("selected Code member %s lacks SHSTK proof", object.Name)
		}
	}
	if closure.RelinkNote != "TETRA_RELINK_LIVENESS_V1=0" {
		return errors.New("baseline relink liveness note differs")
	}
	if closure.Status != "PASS" {
		return errors.New("image closure status is not PASS")
	}
	return nil
}

func validateRelinkMutation(baseline, mutation relinkObservation) error {
	if baseline.CleanRoot == "" || mutation.CleanRoot == "" ||
		baseline.CleanRoot == mutation.CleanRoot {
		return errors.New("relink proof requires two distinct clean roots")
	}
	for label, value := range map[string]string{
		"baseline source": baseline.SourceSHA256,
		"mutation source": mutation.SourceSHA256,
		"baseline object": baseline.ObjectSHA256,
		"mutation object": mutation.ObjectSHA256,
		"baseline note":   baseline.NoteSHA256,
		"mutation note":   mutation.NoteSHA256,
		"baseline map":    baseline.LinkMapRowSHA256,
		"mutation map":    mutation.LinkMapRowSHA256,
		"baseline image":  baseline.ImageSHA256,
		"mutation image":  mutation.ImageSHA256,
	} {
		if !digest(value) {
			return fmt.Errorf("%s digest is invalid", label)
		}
	}
	if baseline.SourceSHA256 == mutation.SourceSHA256 ||
		baseline.ObjectSHA256 == mutation.ObjectSHA256 ||
		baseline.NoteSHA256 == mutation.NoteSHA256 ||
		baseline.LinkMapRowSHA256 == mutation.LinkMapRowSHA256 ||
		baseline.ImageSHA256 == mutation.ImageSHA256 {
		return errors.New("relink source mutation is not live through every named output")
	}
	if baseline.RelinkNote != "TETRA_RELINK_LIVENESS_V1=0" ||
		mutation.RelinkNote != "TETRA_RELINK_LIVENESS_V1=1" {
		return errors.New("relink liveness descriptor is not the exact 0-to-1 mutation")
	}
	if baseline.TextSHA256 != mutation.TextSHA256 ||
		baseline.ExecutableRelocSHA256 != mutation.ExecutableRelocSHA256 ||
		baseline.RuntimeOutputSHA256 != mutation.RuntimeOutputSHA256 {
		return errors.New("relink mutation escaped the note into executable semantics")
	}
	if baseline.PropertyNoteSHA256 != mutation.PropertyNoteSHA256 {
		return errors.New("relink mutation changed or repaired the GNU property note")
	}
	if baseline.PriorArtifactCount != 0 || mutation.PriorArtifactCount != 0 ||
		!baseline.NamedSourceOpened || !mutation.NamedSourceOpened {
		return errors.New("relink used a prior object or did not open the named source")
	}
	return nil
}

func validateELF(path string) error {
	file, err := elf.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	if file.Class != elf.ELFCLASS64 || file.Machine != elf.EM_X86_64 ||
		file.Type != elf.ET_DYN {
		return errors.New("broker ELF identity is not Linux x86-64 ET_DYN")
	}
	for _, program := range file.Progs {
		if program.Type == elf.PT_INTERP {
			return errors.New("broker ELF contains PT_INTERP")
		}
	}
	for _, tag := range []elf.DynTag{
		elf.DT_NEEDED,
		elf.DT_RPATH,
		elf.DT_RUNPATH,
		elf.DT_AUDIT,
		elf.DT_DEPAUDIT,
		elf.DT_FILTER,
		elf.DT_AUXILIARY,
	} {
		values, dynErr := file.DynString(tag)
		if dynErr == nil && len(values) != 0 {
			return fmt.Errorf("broker ELF contains forbidden dynamic tag %s", tag)
		}
	}
	note := file.Section(".note.tetra.relink")
	if note == nil {
		return errors.New("broker ELF lacks .note.tetra.relink")
	}
	raw, err := note.Data()
	if err != nil {
		return err
	}
	if !bytesContainNote(raw, []byte("TETRA_RELINK_LIVENESS_V1=0")) {
		return errors.New("broker ELF relink note descriptor differs")
	}
	return validateSHSTKNote(file)
}

func validateSHSTKNote(file *elf.File) error {
	section := file.Section(".note.gnu.property")
	if section == nil {
		return errors.New("broker ELF lacks GNU property note")
	}
	raw, err := section.Data()
	if err != nil {
		return err
	}
	for offset := 0; offset+16 <= len(raw); {
		namesz := int(binary.LittleEndian.Uint32(raw[offset : offset+4]))
		descsz := int(binary.LittleEndian.Uint32(raw[offset+4 : offset+8]))
		typeValue := binary.LittleEndian.Uint32(raw[offset+8 : offset+12])
		offset += 12
		nameEnd := offset + namesz
		if nameEnd > len(raw) {
			break
		}
		name := raw[offset:nameEnd]
		offset = align4(nameEnd)
		descEnd := offset + descsz
		if descEnd > len(raw) {
			break
		}
		if typeValue == 5 && strings.TrimRight(string(name), "\x00") == "GNU" &&
			propertyHasSHSTK(raw[offset:descEnd]) {
			return nil
		}
		offset = align4(descEnd)
	}
	return errors.New("broker ELF does not prove GNU_PROPERTY_X86_FEATURE_1_SHSTK")
}

func propertyHasSHSTK(raw []byte) bool {
	for offset := 0; offset+8 <= len(raw); {
		propertyType := binary.LittleEndian.Uint32(raw[offset : offset+4])
		dataSize := int(binary.LittleEndian.Uint32(raw[offset+4 : offset+8]))
		offset += 8
		end := offset + dataSize
		if end > len(raw) {
			return false
		}
		if propertyType == 0xc0000002 && dataSize == 4 &&
			binary.LittleEndian.Uint32(raw[offset:end])&2 == 2 {
			return true
		}
		offset = align8(end)
	}
	return false
}

func bytesContainNote(raw, want []byte) bool {
	return strings.Contains(string(raw), string(want))
}

func align4(value int) int { return (value + 3) &^ 3 }
func align8(value int) int { return (value + 7) &^ 7 }

func parseOptions(args []string) (validatorOptions, error) {
	flags := flag.NewFlagSet("validate-actor-broker-relink", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	var o validatorOptions
	flags.StringVar(&o.Closure, "image-closure", "", "")
	flags.StringVar(&o.Proof, "relink-proof", "", "")
	flags.StringVar(&o.ELF, "elf", "", "")
	if err := flags.Parse(args); err != nil || flags.NArg() != 0 {
		return o, errors.New("invalid validator argument grammar")
	}
	if o.Closure == "" || o.Proof == "" || o.ELF == "" {
		return o, errors.New("image-closure, relink-proof, and elf are required")
	}
	return o, nil
}

func run(args []string) error {
	o, err := parseOptions(args)
	if err != nil {
		return err
	}
	var closure imageClosure
	if err := readStrictJSON(o.Closure, &closure); err != nil {
		return err
	}
	if err := validateImageClosure(closure); err != nil {
		return err
	}
	var proof relinkProof
	if err := readStrictJSON(o.Proof, &proof); err != nil {
		return err
	}
	wantChanged := []string{
		"source_sha256",
		"object_sha256",
		"note_sha256",
		"link_map_row_sha256",
		"image_sha256",
	}
	if proof.TaskID != "V1-069C" || proof.Status != "PASS" || proof.Promotable ||
		proof.Authority != "NONAUTHORITY_FOR_V1_104" || !proof.SemanticFieldsEqual ||
		!equalStrings(proof.ChangedFields, wantChanged) {
		return errors.New("relink producer receipt overclaims authority")
	}
	if err := validateRelinkMutation(proof.Baseline, proof.Mutation); err != nil {
		return err
	}
	return validateELF(o.ELF)
}

func readStrictJSON(path string, target any) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if err := strictjson.Decode(raw, target, strictjson.DefaultLimits()); err != nil {
		return fmt.Errorf("decode %s: %w", filepath.Base(path), err)
	}
	return nil
}

func digest(value string) bool {
	if len(value) != 64 {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil
}

func equalStrings(left, right []string) bool {
	if len(left) != len(right) {
		return false
	}
	for index := range left {
		if left[index] != right[index] {
			return false
		}
	}
	return true
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	encoded, _ := json.Marshal(map[string]any{
		"schema":    "tetra.actors.actor-broker-relink-validation.v1",
		"status":    "PASS",
		"authority": "NONAUTHORITY_FOR_V1_104",
	})
	fmt.Fprintln(os.Stdout, string(encoded))
}
