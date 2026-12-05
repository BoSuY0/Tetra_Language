package compiler_test

import "testing"

func TestSurfaceI18nCompiledCatalogsPluralRulesAndLocaleSwitch(t *testing.T) {
	t.Parallel()
	src := `module app.main
import lib.core.i18n as i18n

func main() -> Int
uses alloc, mem:
    var uk_records: []i32 = core.make_i32(i18n.catalog_required_record_words())
    var uk_bytes: []u8 = core.make_u8(256)
    var en_records: []i32 = core.make_i32(i18n.catalog_required_record_words())
    var en_bytes: []u8 = core.make_u8(256)
    var rtl_records: []i32 = core.make_i32(i18n.catalog_required_record_words())
    var rtl_bytes: []u8 = core.make_u8(256)
    let uk: i18n.CompiledCatalog = i18n.catalog_uk_ua(uk_records, uk_bytes)
    let en: i18n.CompiledCatalog = i18n.catalog_en_us(en_records, en_bytes)
    let rtl: i18n.CompiledCatalog = i18n.catalog_ar_xb(rtl_records, rtl_bytes)
    if !i18n.catalog_valid(uk) || !i18n.catalog_valid(en) || !i18n.catalog_valid(rtl):
        return 1

    let uk_title: i18n.LocalizedText = i18n.catalog_lookup(uk, i18n.catalog_key_app_title())
    let uk_build: i18n.LocalizedText = i18n.catalog_lookup(uk, i18n.catalog_key_action_build())
    let en_ready: i18n.LocalizedText = i18n.catalog_lookup(en, i18n.catalog_key_status_ready())
    let rtl_build: i18n.LocalizedText = i18n.catalog_lookup(rtl, i18n.catalog_key_action_build())
    if !i18n.localized_text_equals(uk, uk_title, "Tetra Studio") || !i18n.localized_text_equals(uk, uk_build, "Зібрати"):
        return 2
    if !i18n.localized_text_equals(en, en_ready, "Ready") || !i18n.localized_text_equals(rtl, rtl_build, "بناء"):
        return 3
    let missing: i18n.LocalizedText = i18n.catalog_lookup(uk, 999)
    if missing.status != i18n.catalog_status_missing():
        return 4

    let uk_locale: i18n.Locale = i18n.locale_uk_ua()
    let en_locale: i18n.Locale = i18n.locale_en_us()
    if i18n.plural_category(uk_locale, 1) != i18n.plural_one() || i18n.plural_category(uk_locale, 21) != i18n.plural_one():
        return 5
    if i18n.plural_category(uk_locale, 2) != i18n.plural_few() || i18n.plural_category(uk_locale, 22) != i18n.plural_few():
        return 6
    if i18n.plural_category(uk_locale, 5) != i18n.plural_many() || i18n.plural_category(uk_locale, 11) != i18n.plural_many() || i18n.plural_category(uk_locale, 25) != i18n.plural_many():
        return 7
    if i18n.plural_category(en_locale, 1) != i18n.plural_one() || i18n.plural_category(en_locale, 2) != i18n.plural_other():
        return 8

    var runtime: i18n.LocaleRuntime = i18n.locale_runtime(en_locale)
    if i18n.locale_runtime_generation(runtime) != 1 || i18n.locale_runtime_switch(runtime, uk_locale) != i18n.catalog_status_ok() || i18n.locale_runtime_generation(runtime) != 2:
        return 9
    let selected_locale: i18n.Locale = i18n.locale_runtime_locale(runtime)
    if selected_locale.language != i18n.language_uk():
        return 9
    let rtl_locale: i18n.Locale = i18n.locale_ar_xb()
    if !i18n.locale_supported(rtl_locale) || i18n.locale_direction(rtl_locale) != i18n.direction_rtl() || i18n.locale_runtime_switch(runtime, rtl_locale) != i18n.catalog_status_ok() || i18n.locale_runtime_generation(runtime) != 3:
        return 10
    return 42
`
	stdout, exitCode := buildAndRunSurfaceScene(t, src)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("Surface 2 compiled i18n catalog mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}

func TestSurfaceI18nFormatsLocalizedNumbersAndDatesWithoutAllocation(t *testing.T) {
	t.Parallel()
	src := `module app.main
import lib.core.i18n as i18n

func main() -> Int
uses alloc, mem:
    var out: []u8 = core.make_u8(64)
    let en_number: i18n.FormattedText = i18n.format_integer(i18n.locale_en_us(), 1234567, out)
    if !i18n.formatted_text_equals(out, en_number, "1,234,567"):
        return 1
    let uk_number: i18n.FormattedText = i18n.format_integer(i18n.locale_uk_ua(), -1234567, out)
    if !i18n.formatted_text_equals(out, uk_number, "-1 234 567"):
        return 2
    let min_number: i18n.FormattedText = i18n.format_integer(i18n.locale_en_us(), -2147483648, out)
    if !i18n.formatted_text_equals(out, min_number, "-2,147,483,648"):
        return 3
    let en_date: i18n.FormattedText = i18n.format_date(i18n.locale_en_us(), 2026, 7, 11, out)
    if !i18n.formatted_text_equals(out, en_date, "07/11/2026"):
        return 4
    let uk_date: i18n.FormattedText = i18n.format_date(i18n.locale_uk_ua(), 2026, 7, 11, out)
    if !i18n.formatted_text_equals(out, uk_date, "11.07.2026"):
        return 5
    let rtl_date: i18n.FormattedText = i18n.format_date(i18n.locale_ar_xb(), 2026, 7, 11, out)
    if !i18n.formatted_text_equals(out, rtl_date, "2026/07/11"):
        return 6
    let invalid_date: i18n.FormattedText = i18n.format_date(i18n.locale_uk_ua(), 2025, 2, 29, out)
    if invalid_date.status != i18n.catalog_status_invalid() || invalid_date.len != 0:
        return 7
    var tiny: []u8 = core.make_u8(4)
    let overflow: i18n.FormattedText = i18n.format_integer(i18n.locale_en_us(), 1234567, tiny)
    if overflow.status != i18n.catalog_status_capacity() || overflow.len != 0:
        return 8
    return 42
`
	stdout, exitCode := buildAndRunSurfaceScene(t, src)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("Surface 2 localized number/date format mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}
