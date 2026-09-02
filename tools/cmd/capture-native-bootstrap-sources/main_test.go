package main

import (
	"bytes"
	"context"
	"crypto"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"github.com/ProtonMail/go-crypto/openpgp"
	openpgppacket "github.com/ProtonMail/go-crypto/openpgp/packet"
)

const sigstoreTrustFingerprint = "SIGSTORE_TUF_TARGET_SHA256:6494e21ea73fa7ee769f85f57d5a3e6a08725eae1e38c755fc3517c9e6bc0b66"

func TestParseOptionsRequiresRegisteredV11DescriptorProfile(t *testing.T) {
	got, err := parseOptions([]string{
		"--recipe-fd=3", "--ca-bundle-fd=4", "--keyring-fd=5",
		"--site", "HOST_I", "--cas-root-fd=6", "--receipt-fd=7",
		"--response-set-fd=8",
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.recipeFD != 3 || got.caBundleFD != 4 || got.keyringFD != 5 ||
		got.casRootFD != 6 || got.receiptFD != 7 || got.responseSetFD != 8 || got.site != "HOST_I" {
		t.Fatalf("options = %#v", got)
	}
	for _, mutation := range [][]string{
		{"--recipe-fd=9", "--ca-bundle-fd=4", "--keyring-fd=5", "--site", "HOST_I", "--cas-root-fd=6", "--receipt-fd=7", "--response-set-fd=8"},
		{"--recipe-fd=3", "--ca-bundle-fd=4", "--keyring-fd=5", "--site", "intel", "--cas-root-fd=6", "--receipt-fd=7", "--response-set-fd=8"},
		{"--mode", "fixture", "--site", "HOST_I"},
	} {
		if _, err := parseOptions(mutation); err == nil {
			t.Fatalf("accepted stale/mutated argv: %v", mutation)
		}
	}
}

func TestHTTPTerminalIdentityMismatchErrorBindsContextWithoutQuery(t *testing.T) {
	requestURL, err := url.Parse(
		"https://release-assets.githubusercontent.com/object/path?token=secret",
	)
	if err != nil {
		t.Fatal(err)
	}
	got := httpTerminalIdentityMismatchError(
		"SL-TEST", "AUTH-TEST", 1, 1, http.StatusForbidden, requestURL,
	).Error()
	want := "HTTP terminal identity mismatch: source_id=SL-TEST object_id=AUTH-TEST " +
		"redirect_ordinal=1 expected_redirect_count=1 status=403 " +
		"terminal=https://release-assets.githubusercontent.com/object/path"
	if got != want {
		t.Fatalf("terminal mismatch diagnostic = %q, want %q", got, want)
	}
	if strings.Contains(got, "token") || strings.Contains(got, "secret") {
		t.Fatalf("terminal mismatch diagnostic disclosed query: %q", got)
	}
}

func TestHTTPUnlistedRedirectErrorBindsSanitizedLocation(t *testing.T) {
	requestURL, err := url.Parse(
		"https://source-user:source-secret@gitlab.freedesktop.org/wayland/wayland/-/releases/1.25.0/downloads/wayland-1.25.0.tar.xz?source-token=secret",
	)
	if err != nil {
		t.Fatal(err)
	}
	destinationURL, err := url.Parse(
		"https://destination-user:destination-secret@objects.freedesktop.org/wayland-1.25.0.tar.xz?download-token=secret",
	)
	if err != nil {
		t.Fatal(err)
	}
	got := httpUnlistedRedirectError(
		"SL-WAYLAND-1_25", "SL-WAYLAND-1_25", 0, 0,
		http.StatusFound, requestURL, destinationURL,
	).Error()
	want := "HTTP unlisted redirect: source_id=SL-WAYLAND-1_25 object_id=SL-WAYLAND-1_25 " +
		"redirect_ordinal=0 expected_redirect_count=0 status=302 " +
		"source=https://gitlab.freedesktop.org/wayland/wayland/-/releases/1.25.0/downloads/wayland-1.25.0.tar.xz " +
		"destination=https://objects.freedesktop.org/wayland-1.25.0.tar.xz"
	if got != want {
		t.Fatalf("unlisted redirect diagnostic = %q, want %q", got, want)
	}
	for _, secret := range []string{
		"source-user", "source-secret", "source-token",
		"destination-user", "destination-secret", "download-token",
	} {
		if strings.Contains(got, secret) {
			t.Fatalf("unlisted redirect diagnostic disclosed %q: %q", secret, got)
		}
	}
}

func TestValidateDerivedDebianSnapshotRedirectAcceptsBoundedSameHostObjectPath(t *testing.T) {
	requestURL, err := url.Parse(
		"https://snapshot.debian.org/archive/debian/20260715T000000Z/pool/main/b/bash/bash_5.2.15-2+b13_amd64.deb",
	)
	if err != nil {
		t.Fatal(err)
	}
	destinationURL, err := url.Parse(
		"https://snapshot.debian.org/file/c3d560d63523ba240e565376b57724de72e89e6b/bash_5.2.15-2%2Bb13_amd64.deb",
	)
	if err != nil {
		t.Fatal(err)
	}
	if !validateDerivedDebianSnapshotRedirect(requestURL, destinationURL, http.StatusFound) {
		t.Fatal("bounded Debian snapshot redirect rejected")
	}
	for name, raw := range map[string]string{
		"cross-host":       "https://example.invalid/file/c3d560d63523ba240e565376b57724de72e89e6b/bash_5.2.15-2%2Bb13_amd64.deb",
		"short-object":     "https://snapshot.debian.org/file/c3d560d63523ba240e565376b57724de72e89e6/bash_5.2.15-2%2Bb13_amd64.deb",
		"uppercase-object": "https://snapshot.debian.org/file/C3D560D63523BA240E565376B57724DE72E89E6B/bash_5.2.15-2%2Bb13_amd64.deb",
		"wrong-basename":   "https://snapshot.debian.org/file/c3d560d63523ba240e565376b57724de72e89e6b/other.deb",
		"query":            "https://snapshot.debian.org/file/c3d560d63523ba240e565376b57724de72e89e6b/bash_5.2.15-2%2Bb13_amd64.deb?token=secret",
	} {
		mutation, err := url.Parse(raw)
		if err != nil {
			t.Fatal(err)
		}
		if validateDerivedDebianSnapshotRedirect(requestURL, mutation, http.StatusFound) {
			t.Fatalf("accepted %s mutation", name)
		}
	}
	if validateDerivedDebianSnapshotRedirect(requestURL, destinationURL, http.StatusMovedPermanently) {
		t.Fatal("accepted non-302 Debian snapshot redirect")
	}
}

func TestHTTPListedRedirectMismatchErrorBindsSanitizedExpectedAndObservedIdentity(t *testing.T) {
	requestURL, err := url.Parse(
		"https://source-user:source-secret@example.com/source.tar.xz?source-token=secret",
	)
	if err != nil {
		t.Fatal(err)
	}
	destinationURL, err := url.Parse(
		"https://destination-user:destination-secret@objects.example.net/changed.tar.xz?download-token=secret",
	)
	if err != nil {
		t.Fatal(err)
	}
	expected := map[string]any{
		"status":           json.Number("302"),
		"source_host":      "example.com",
		"destination_host": "objects.example.net",
		"destination_path": "/expected.tar.xz",
	}
	got := httpListedRedirectMismatchError(
		"SL-TEST", "AUTH-TEST", 1, 2, http.StatusFound,
		requestURL, destinationURL, expected,
	).Error()
	want := "HTTP listed redirect identity mismatch: source_id=SL-TEST object_id=AUTH-TEST " +
		"redirect_ordinal=1 expected_redirect_count=2 status=302 " +
		"source=https://example.com/source.tar.xz " +
		"destination=https://objects.example.net/changed.tar.xz " +
		"expected_status=302 expected_source_host=example.com " +
		"expected_destination_host=objects.example.net expected_destination_path=/expected.tar.xz " +
		"destination_userinfo_present=true destination_fragment_present=false " +
		"destination_query_present=true destination_query_profile=OTHER " +
		"destination_query_pair_count=1 destination_query_key_count=1 " +
		"destination_query_key_set_sha256=9c4f6cfdfff40c629a0200b416fa5e754ce416cd11ecce01bde9baded075de37"
	if got != want {
		t.Fatalf("listed redirect mismatch diagnostic = %q, want %q", got, want)
	}
	for _, secret := range []string{
		"source-user", "source-secret", "source-token",
		"destination-user", "destination-secret", "download-token",
	} {
		if strings.Contains(got, secret) {
			t.Fatalf("listed redirect mismatch diagnostic disclosed %q: %q", secret, got)
		}
	}
}

func TestHTTPListedRedirectMismatchErrorAddsSanitizedWaylandSignatureQueryProfiles(t *testing.T) {
	requestURL, err := url.Parse(
		"https://gitlab.freedesktop.org" + waylandSignatureUploadPath,
	)
	if err != nil {
		t.Fatal(err)
	}
	query := url.Values{
		"X-Amz-Algorithm":              {"AWS4-HMAC-SHA256"},
		"X-Amz-Credential":             {"ABCDEFGHIJKLMNOPQRST/20260829/eu-central-1/s3/aws4_request"},
		"X-Amz-Date":                   {"20260829T010203Z"},
		"X-Amz-Expires":                {"600"},
		"X-Amz-Signature":              {strings.Repeat("a", 64)},
		"X-Amz-SignedHeaders":          {"host"},
		"response-content-disposition": {`attachment; filename="wayland-1.25.0.tar.xz.sig"`},
		"response-content-type":        {"application/pgp-signature"},
	}
	destinationURL, err := url.Parse(
		"https://fsn1.your-objectstorage.com" + waylandSignatureObjectStoragePath + "?" + query.Encode(),
	)
	if err != nil {
		t.Fatal(err)
	}
	expected := map[string]any{
		"status":           json.Number("302"),
		"source_host":      "gitlab.freedesktop.org",
		"destination_host": "fsn1.your-objectstorage.com",
		"destination_path": waylandSignatureObjectStoragePath,
	}
	got := httpListedRedirectMismatchError(
		"SL-WAYLAND-1_25", "SIG-WAYLAND-1_25", 1, 2,
		http.StatusFound, requestURL, destinationURL, expected,
	).Error()
	wantSuffix := "destination_query_exact_key_set=true " +
		"destination_query_base_sigv4_profile=VALID " +
		"destination_query_content_disposition_profile=ATTACHMENT_SIGNATURE_FILENAME " +
		"destination_query_content_type_profile=APPLICATION_PGP_SIGNATURE"
	if !strings.Contains(got, wantSuffix) {
		t.Fatalf("listed redirect signature query diagnostic = %q, missing %q", got, wantSuffix)
	}
	for _, secret := range []string{
		query.Get("X-Amz-Credential"), query.Get("X-Amz-Signature"),
		query.Get("X-Amz-Date"), query.Get("X-Amz-Expires"),
	} {
		if strings.Contains(got, secret) {
			t.Fatalf("signature query diagnostic disclosed a raw query value: %q", got)
		}
	}
}

func TestWaylandSignatureResponseOverrideDiagnosticProfilesDoNotReturnRawValues(t *testing.T) {
	for _, test := range []struct {
		name  string
		value string
		want  string
	}{
		{"absent", "", "ABSENT"},
		{"no filename", "attachment", "ATTACHMENT_NO_FILENAME"},
		{"signature filename", `attachment; filename="wayland-1.25.0.tar.xz.sig"`, "ATTACHMENT_SIGNATURE_FILENAME"},
		{"archive filename", `attachment; filename="wayland-1.25.0.tar.xz"`, "ATTACHMENT_ARCHIVE_FILENAME"},
		{"other filename", `attachment; filename="secret-name.sig"`, "ATTACHMENT_OTHER_FILENAME"},
		{"non attachment", "inline", "NON_ATTACHMENT"},
		{"control character", "attachment\r\nsecret", "CONTROL_CHARACTER"},
	} {
		t.Run("disposition "+test.name, func(t *testing.T) {
			got := waylandResponseContentDispositionProfile(test.value)
			if got != test.want {
				t.Fatalf("profile = %q, want %q", got, test.want)
			}
			if strings.Contains(got, "secret") {
				t.Fatalf("profile disclosed raw value: %q", got)
			}
		})
	}
	for _, test := range []struct {
		name  string
		value string
		want  string
	}{
		{"absent", "", "ABSENT"},
		{"octet stream", "application/octet-stream", "APPLICATION_OCTET_STREAM"},
		{"xz", "application/x-xz", "APPLICATION_X_XZ"},
		{"pgp", "application/pgp-signature", "APPLICATION_PGP_SIGNATURE"},
		{"other", "application/secret-type", "OTHER"},
		{"parameters", "text/plain; charset=secret", "PARAMETERS_PRESENT"},
		{"control character", "text/plain\r\nsecret", "CONTROL_CHARACTER"},
	} {
		t.Run("content type "+test.name, func(t *testing.T) {
			got := waylandResponseContentTypeProfile(test.value)
			if got != test.want {
				t.Fatalf("profile = %q, want %q", got, test.want)
			}
			if strings.Contains(got, "secret") {
				t.Fatalf("profile disclosed raw value: %q", got)
			}
		})
	}
}

func TestValidateRedirectIdentityAcceptsOnlyExactWaylandAWSSigV4ResponseOverrideQuery(t *testing.T) {
	const destinationPath = "/fdo-gitlab-uploads/%40hashed/89/aa/" +
		"89aa1e580023722db67646e8149eb246c748e180e34a1cf679ab0b41a416d904/" +
		"188c2b7990519dc7c24e3a474a18d3a0/wayland-1.25.0.tar.xz"
	requestURL, err := url.Parse(
		"https://gitlab.freedesktop.org/-/project/121/uploads/" +
			"188c2b7990519dc7c24e3a474a18d3a0/wayland-1.25.0.tar.xz",
	)
	if err != nil {
		t.Fatal(err)
	}
	query := url.Values{
		"X-Amz-Algorithm":     {"AWS4-HMAC-SHA256"},
		"X-Amz-Credential":    {"ABCDEFGHIJKLMNOPQRST/20260828/eu-central-1/s3/aws4_request"},
		"X-Amz-Date":          {"20260828T164510Z"},
		"X-Amz-Expires":       {"600"},
		"X-Amz-Signature":     {strings.Repeat("a", 64)},
		"X-Amz-SignedHeaders": {"host"},
	}
	expected := map[string]any{
		"status":           json.Number("302"),
		"source_host":      "gitlab.freedesktop.org",
		"destination_host": "fsn1.your-objectstorage.com",
		"destination_path": destinationPath,
	}
	baseDestinationURL, err := url.Parse(
		"https://fsn1.your-objectstorage.com" + destinationPath + "?" + query.Encode(),
	)
	if err != nil {
		t.Fatal(err)
	}
	if err := validateRedirectIdentity(
		"SL-WAYLAND-1_25", requestURL, baseDestinationURL, http.StatusFound, expected,
	); err != nil {
		t.Fatalf("historical six-key Wayland AWS SigV4 redirect rejected: %v", err)
	}
	query.Set("response-content-disposition", `attachment; filename="wayland-1.25.0.tar.xz"`)
	query.Set("response-content-type", "application/octet-stream")
	destinationURL, err := url.Parse(
		"https://fsn1.your-objectstorage.com" + destinationPath + "?" + query.Encode(),
	)
	if err != nil {
		t.Fatal(err)
	}
	if err := validateRedirectIdentity(
		"SL-WAYLAND-1_25", requestURL, destinationURL, http.StatusFound, expected,
	); err != nil {
		t.Fatalf("exact Wayland AWS SigV4 response-override redirect rejected: %v", err)
	}
	shape := describeRedirectQuery(destinationURL)
	if !shape.present || shape.profile != "AWS_SIGV4_RESPONSE_OVERRIDES_V1" || shape.pairCount != 8 || shape.keyCount != 8 || shape.keySetSHA256 != "b2719c5e7363895b48a1905348bb64ce60e93e87fc3eb4ec01299cacabd6fcf9" {
		t.Fatalf("AWS SigV4 response-override query shape = %#v", shape)
	}
	missingResponseContentType := cloneURLValues(
		query, "response-content-type", query.Get("response-content-type"),
	)
	missingResponseContentType.Del("response-content-type")

	mutations := []struct {
		name     string
		sourceID string
		query    url.Values
	}{
		{name: "wrong source", sourceID: "SL-OTHER", query: query},
		{name: "extra key", sourceID: "SL-WAYLAND-1_25", query: cloneURLValues(query, "extra", "value")},
		{name: "wrong algorithm", sourceID: "SL-WAYLAND-1_25", query: cloneURLValues(query, "X-Amz-Algorithm", "AWS4-HMAC-SHA1")},
		{name: "wrong signed headers", sourceID: "SL-WAYLAND-1_25", query: cloneURLValues(query, "X-Amz-SignedHeaders", "host;x-extra")},
		{name: "long expiry", sourceID: "SL-WAYLAND-1_25", query: cloneURLValues(query, "X-Amz-Expires", "604801")},
		{name: "short signature", sourceID: "SL-WAYLAND-1_25", query: cloneURLValues(query, "X-Amz-Signature", strings.Repeat("a", 63))},
		{name: "credential date mismatch", sourceID: "SL-WAYLAND-1_25", query: cloneURLValues(query, "X-Amz-Credential", "ABCDEFGHIJKLMNOPQRST/20260827/eu-central-1/s3/aws4_request")},
		{name: "response disposition injection", sourceID: "SL-WAYLAND-1_25", query: cloneURLValues(query, "response-content-disposition", "attachment\r\nX-Test: injected")},
		{name: "inline response disposition", sourceID: "SL-WAYLAND-1_25", query: cloneURLValues(query, "response-content-disposition", "inline")},
		{name: "invalid response content type", sourceID: "SL-WAYLAND-1_25", query: cloneURLValues(query, "response-content-type", "application/octet-stream; charset=utf-8")},
		{name: "signature response content type", sourceID: "SL-WAYLAND-1_25", query: cloneURLValues(query, "response-content-type", "application/pgp-signature")},
		{name: "missing response content type", sourceID: "SL-WAYLAND-1_25", query: missingResponseContentType},
	}
	for _, mutation := range mutations {
		t.Run(mutation.name, func(t *testing.T) {
			changed := *destinationURL
			changed.RawQuery = mutation.query.Encode()
			if err := validateRedirectIdentity(
				mutation.sourceID, requestURL, &changed, http.StatusFound, expected,
			); err == nil {
				t.Fatal("mutated Wayland AWS SigV4 redirect accepted")
			}
		})
	}

	duplicate := *destinationURL
	duplicate.RawQuery += "&X-Amz-Date=20260828T164510Z"
	duplicateOverride := *destinationURL
	duplicateOverride.RawQuery += "&response-content-type=application%2Foctet-stream"
	userinfo := *destinationURL
	userinfo.User = url.UserPassword("user", "secret")
	fragment := *destinationURL
	fragment.Fragment = "fragment"
	wrongPath := *destinationURL
	wrongPath.Path = "/other/wayland-1.25.0.tar.xz"
	wrongPath.RawPath = ""
	for name, changed := range map[string]*url.URL{
		"duplicate query key":         &duplicate,
		"duplicate response override": &duplicateOverride,
		"userinfo":                    &userinfo,
		"fragment":                    &fragment,
		"wrong path":                  &wrongPath,
	} {
		t.Run(name, func(t *testing.T) {
			if err := validateRedirectIdentity(
				"SL-WAYLAND-1_25", requestURL, changed, http.StatusFound, expected,
			); err == nil {
				t.Fatal("mutated Wayland redirect accepted")
			}
		})
	}
}

func TestValidateRedirectIdentityAcceptsOnlyExactWaylandProtocolsAWSSigV4ResponseOverrideQuery(t *testing.T) {
	requestURL, err := url.Parse(
		"https://gitlab.freedesktop.org" + waylandProtocolsUploadPath,
	)
	if err != nil {
		t.Fatal(err)
	}
	query := url.Values{
		"X-Amz-Algorithm":              {"AWS4-HMAC-SHA256"},
		"X-Amz-Credential":             {"ABCDEFGHIJKLMNOPQRST/20260829/eu-central-1/s3/aws4_request"},
		"X-Amz-Date":                   {"20260829T050000Z"},
		"X-Amz-Expires":                {"600"},
		"X-Amz-Signature":              {strings.Repeat("a", 64)},
		"X-Amz-SignedHeaders":          {"host"},
		"response-content-disposition": {`attachment; filename="wayland-protocols-1.49.tar.xz"`},
		"response-content-type":        {"application/octet-stream"},
	}
	expected := map[string]any{
		"status":           json.Number("302"),
		"source_host":      "gitlab.freedesktop.org",
		"destination_host": "fsn1.your-objectstorage.com",
		"destination_path": waylandProtocolsObjectStoragePath,
	}
	destinationURL, err := url.Parse(
		"https://fsn1.your-objectstorage.com" +
			waylandProtocolsObjectStoragePath + "?" + query.Encode(),
	)
	if err != nil {
		t.Fatal(err)
	}
	if err := validateRedirectIdentity(
		"SL-WAYLAND-PROTOCOLS-1_49", requestURL, destinationURL,
		http.StatusFound, expected,
	); err != nil {
		t.Fatalf("exact Wayland protocols AWS SigV4 response-override redirect rejected: %v", err)
	}
	shape := describeRedirectQuery(destinationURL)
	if !shape.present ||
		shape.profile != "AWS_SIGV4_WAYLAND_PROTOCOLS_RESPONSE_OVERRIDES_V1" ||
		shape.pairCount != 8 || shape.keyCount != 8 ||
		shape.keySetSHA256 != "b2719c5e7363895b48a1905348bb64ce60e93e87fc3eb4ec01299cacabd6fcf9" {
		t.Fatalf("Wayland protocols AWS SigV4 query shape = %#v", shape)
	}
	if err := validateRedirectIdentityForDecision(
		v48DecisionID, "SL-WAYLAND-PROTOCOLS-1_49", requestURL,
		destinationURL, http.StatusFound, expected,
	); err == nil {
		t.Fatal("historical Native V48 accepted the V49 signed-query successor")
	}
	if historical := describeRedirectQueryForDecision(v48DecisionID, destinationURL); historical.profile != "OTHER" {
		t.Fatalf("historical Wayland protocols query profile = %q", historical.profile)
	}
	xzQuery := cloneURLValues(query, "response-content-type", "application/x-xz")
	xzDestinationURL := *destinationURL
	xzDestinationURL.RawQuery = xzQuery.Encode()
	if err := validateRedirectIdentity(
		"SL-WAYLAND-PROTOCOLS-1_49", requestURL, &xzDestinationURL,
		http.StatusFound, expected,
	); err != nil {
		t.Fatalf("exact Wayland protocols application/x-xz redirect rejected: %v", err)
	}

	mutations := map[string]url.Values{
		"wrong filename": cloneURLValues(query, "response-content-disposition", `attachment; filename="wayland-1.25.0.tar.xz"`),
		"inline":         cloneURLValues(query, "response-content-disposition", "inline"),
		"injection":      cloneURLValues(query, "response-content-disposition", "attachment\r\nX-Test: injected"),
		"wrong type":     cloneURLValues(query, "response-content-type", "application/pgp-signature"),
		"extra key":      cloneURLValues(query, "extra", "value"),
		"long expiry":    cloneURLValues(query, "X-Amz-Expires", "604801"),
		"short signature": cloneURLValues(
			query, "X-Amz-Signature", strings.Repeat("a", 63),
		),
	}
	for name, mutation := range mutations {
		t.Run(name, func(t *testing.T) {
			changed := *destinationURL
			changed.RawQuery = mutation.Encode()
			if err := validateRedirectIdentity(
				"SL-WAYLAND-PROTOCOLS-1_49", requestURL, &changed,
				http.StatusFound, expected,
			); err == nil {
				t.Fatal("mutated Wayland protocols signed query accepted")
			}
		})
	}

	duplicate := *destinationURL
	duplicate.RawQuery += "&response-content-type=application%2Foctet-stream"
	wrongSourcePath := *requestURL
	wrongSourcePath.Path = "/-/project/2891/uploads/other/wayland-protocols-1.49.tar.xz"
	wrongDestinationPath := *destinationURL
	wrongDestinationPath.Path = "/other/wayland-protocols-1.49.tar.xz"
	wrongDestinationPath.RawPath = ""
	userinfo := *destinationURL
	userinfo.User = url.UserPassword("user", "secret")
	fragment := *destinationURL
	fragment.Fragment = "fragment"
	for name, tuple := range map[string]struct {
		sourceID    string
		request     *url.URL
		destination *url.URL
	}{
		"wrong source ID":     {"SL-OTHER", requestURL, destinationURL},
		"duplicate query key": {"SL-WAYLAND-PROTOCOLS-1_49", requestURL, &duplicate},
		"wrong source path":   {"SL-WAYLAND-PROTOCOLS-1_49", &wrongSourcePath, destinationURL},
		"wrong destination":   {"SL-WAYLAND-PROTOCOLS-1_49", requestURL, &wrongDestinationPath},
		"userinfo":            {"SL-WAYLAND-PROTOCOLS-1_49", requestURL, &userinfo},
		"fragment":            {"SL-WAYLAND-PROTOCOLS-1_49", requestURL, &fragment},
	} {
		t.Run(name, func(t *testing.T) {
			if err := validateRedirectIdentity(
				tuple.sourceID, tuple.request, tuple.destination,
				http.StatusFound, expected,
			); err == nil {
				t.Fatal("mutated Wayland protocols redirect tuple accepted")
			}
		})
	}
}

func TestValidateRedirectIdentityAcceptsOnlyExactWaylandSignatureAWSSigV4ResponseOverrideQuery(t *testing.T) {
	const destinationPath = "/fdo-gitlab-uploads/%40hashed/89/aa/" +
		"89aa1e580023722db67646e8149eb246c748e180e34a1cf679ab0b41a416d904/" +
		"3adc293987ec20e30e523a705a8ddeed/wayland-1.25.0.tar.xz.sig"
	requestURL, err := url.Parse(
		"https://gitlab.freedesktop.org/-/project/121/uploads/" +
			"3adc293987ec20e30e523a705a8ddeed/wayland-1.25.0.tar.xz.sig",
	)
	if err != nil {
		t.Fatal(err)
	}
	query := url.Values{
		"X-Amz-Algorithm":              {"AWS4-HMAC-SHA256"},
		"X-Amz-Credential":             {"ABCDEFGHIJKLMNOPQRST/20260828/eu-central-1/s3/aws4_request"},
		"X-Amz-Date":                   {"20260828T200858Z"},
		"X-Amz-Expires":                {"600"},
		"X-Amz-Signature":              {strings.Repeat("a", 64)},
		"X-Amz-SignedHeaders":          {"host"},
		"response-content-disposition": {`attachment; filename="wayland-1.25.0.tar.xz.sig"`},
		"response-content-type":        {"application/octet-stream"},
	}
	expected := map[string]any{
		"status":           json.Number("302"),
		"source_host":      "gitlab.freedesktop.org",
		"destination_host": "fsn1.your-objectstorage.com",
		"destination_path": destinationPath,
	}
	destinationURL, err := url.Parse(
		"https://fsn1.your-objectstorage.com" + destinationPath + "?" + query.Encode(),
	)
	if err != nil {
		t.Fatal(err)
	}
	if err := validateRedirectIdentity(
		"SL-WAYLAND-1_25", requestURL, destinationURL, http.StatusFound, expected,
	); err != nil {
		t.Fatalf("exact Wayland signature AWS SigV4 response-override redirect rejected: %v", err)
	}
	shape := describeRedirectQuery(destinationURL)
	if !shape.present || shape.profile != "AWS_SIGV4_SIGNATURE_RESPONSE_OVERRIDES_V1" ||
		shape.pairCount != 8 || shape.keyCount != 8 ||
		shape.keySetSHA256 != "b2719c5e7363895b48a1905348bb64ce60e93e87fc3eb4ec01299cacabd6fcf9" {
		t.Fatalf("signature AWS SigV4 response-override query shape = %#v", shape)
	}
	pgpQuery := cloneURLValues(
		query, "response-content-type", "application/pgp-signature",
	)
	pgpDestinationURL := *destinationURL
	pgpDestinationURL.RawQuery = pgpQuery.Encode()
	if err := validateRedirectIdentity(
		"SL-WAYLAND-1_25", requestURL, &pgpDestinationURL, http.StatusFound, expected,
	); err != nil {
		t.Fatalf("exact Wayland signature application/pgp-signature redirect rejected: %v", err)
	}
	if shape := describeRedirectQuery(&pgpDestinationURL); shape.profile != "AWS_SIGV4_SIGNATURE_RESPONSE_OVERRIDES_V1" {
		t.Fatalf("active application/pgp-signature query profile = %q", shape.profile)
	}
	if err := validateRedirectIdentityForDecision(
		v45DecisionID, "SL-WAYLAND-1_25", requestURL, &pgpDestinationURL,
		http.StatusFound, expected,
	); err == nil {
		t.Fatal("historical Native V45 accepted the V46 application/pgp-signature successor")
	}
	if shape := describeRedirectQueryForDecision(v45DecisionID, &pgpDestinationURL); shape.profile != "OTHER" {
		t.Fatalf("historical application/pgp-signature query profile = %q", shape.profile)
	}
	if err := validateRedirectIdentityForDecision(
		v46DecisionID, "SL-WAYLAND-1_25", requestURL, &pgpDestinationURL,
		http.StatusFound, expected,
	); err != nil {
		t.Fatalf("historical Native V46 rejected its application/pgp-signature authority: %v", err)
	}
	if err := validateRedirectIdentityForDecision(
		v47DecisionID, "SL-WAYLAND-1_25", requestURL, &pgpDestinationURL,
		http.StatusFound, expected,
	); err != nil {
		t.Fatalf("historical Native V47 rejected its application/pgp-signature authority: %v", err)
	}
	if err := validateRedirectIdentityForDecision(
		v48DecisionID, "SL-WAYLAND-1_25", requestURL, &pgpDestinationURL,
		http.StatusFound, expected,
	); err != nil {
		t.Fatalf("historical Native V48 rejected its application/pgp-signature authority: %v", err)
	}

	mutations := map[string]url.Values{
		"archive filename": cloneURLValues(query, "response-content-disposition", `attachment; filename="wayland-1.25.0.tar.xz"`),
		"wrong filename":   cloneURLValues(query, "response-content-disposition", `attachment; filename="other.sig"`),
		"inline":           cloneURLValues(query, "response-content-disposition", "inline"),
		"injection":        cloneURLValues(query, "response-content-disposition", "attachment\r\nX-Test: injected"),
		"wrong type":       cloneURLValues(query, "response-content-type", "text/plain"),
		"archive type":     cloneURLValues(query, "response-content-type", "application/x-xz"),
		"extra key":        cloneURLValues(query, "extra", "value"),
	}
	for name, mutation := range mutations {
		t.Run(name, func(t *testing.T) {
			changed := *destinationURL
			changed.RawQuery = mutation.Encode()
			if err := validateRedirectIdentity(
				"SL-WAYLAND-1_25", requestURL, &changed, http.StatusFound, expected,
			); err == nil {
				t.Fatal("mutated Wayland signature response-override redirect accepted")
			}
		})
	}

	duplicate := *destinationURL
	duplicate.RawQuery += "&response-content-type=application%2Foctet-stream"
	wrongSource := *requestURL
	wrongSource.Path = "/-/project/121/uploads/other/wayland-1.25.0.tar.xz.sig"
	wrongDestination := *destinationURL
	wrongDestination.Path = "/other/wayland-1.25.0.tar.xz.sig"
	wrongDestination.RawPath = ""
	for name, changed := range map[string]struct {
		request     *url.URL
		destination *url.URL
	}{
		"duplicate query key": {requestURL, &duplicate},
		"wrong source path":   {&wrongSource, destinationURL},
		"wrong destination":   {requestURL, &wrongDestination},
	} {
		t.Run(name, func(t *testing.T) {
			if err := validateRedirectIdentity(
				"SL-WAYLAND-1_25", changed.request, changed.destination,
				http.StatusFound, expected,
			); err == nil {
				t.Fatal("mutated Wayland signature redirect tuple accepted")
			}
		})
	}
}

func cloneURLValues(source url.Values, key, value string) url.Values {
	result := make(url.Values, len(source)+1)
	for current, values := range source {
		result[current] = append([]string(nil), values...)
	}
	result.Set(key, value)
	return result
}

func TestWaylandProtocolsSignatureResponseOverrideAcceptanceIsExactAndHistoricalFailClosed(t *testing.T) {
	requestURL, err := url.Parse(
		"https://gitlab.freedesktop.org/-/project/2891/uploads/" +
			"2eef3050ed35526c58d0d361f7b822b2/wayland-protocols-1.49.tar.xz.sig",
	)
	if err != nil {
		t.Fatal(err)
	}
	query := url.Values{
		"X-Amz-Algorithm":              {"AWS4-HMAC-SHA256"},
		"X-Amz-Credential":             {"ABCDEFGHIJKLMNOPQRST/20260829/eu-central-1/s3/aws4_request"},
		"X-Amz-Date":                   {"20260829T070000Z"},
		"X-Amz-Expires":                {"600"},
		"X-Amz-Signature":              {strings.Repeat("b", 64)},
		"X-Amz-SignedHeaders":          {"host"},
		"response-content-disposition": {`attachment; filename="wayland-protocols-1.49.tar.xz.sig"`},
		"response-content-type":        {"application/pgp-signature"},
	}
	destinationPath := waylandProtocolsSignatureObjectStoragePath
	destinationURL, err := url.Parse(
		"https://fsn1.your-objectstorage.com" + destinationPath + "?" + query.Encode(),
	)
	if err != nil {
		t.Fatal(err)
	}
	expected := map[string]any{
		"status":           json.Number("302"),
		"source_host":      "gitlab.freedesktop.org",
		"destination_host": "fsn1.your-objectstorage.com",
		"destination_path": destinationPath,
	}
	if err := validateRedirectIdentityForDecision(
		decisionID, "SL-WAYLAND-PROTOCOLS-1_49", requestURL, destinationURL,
		http.StatusFound, expected,
	); err != nil {
		t.Fatalf("active Native V54 rejected the exact protocols signature query: %v", err)
	}
	if shape := describeRedirectQueryForDecision(decisionID, destinationURL); shape.profile != "AWS_SIGV4_WAYLAND_PROTOCOLS_SIGNATURE_RESPONSE_OVERRIDES_V1" {
		t.Fatalf("active Native V56 protocols signature profile = %q", shape.profile)
	}
	if err := validateRedirectIdentityForDecision(
		v53DecisionID, "SL-WAYLAND-PROTOCOLS-1_49", requestURL, destinationURL,
		http.StatusFound, expected,
	); err != nil {
		t.Fatalf("historical Native V53 rejected its exact protocols signature query: %v", err)
	}
	if shape := describeRedirectQueryForDecision(v53DecisionID, destinationURL); shape.profile != "AWS_SIGV4_WAYLAND_PROTOCOLS_SIGNATURE_RESPONSE_OVERRIDES_V1" {
		t.Fatalf("historical Native V53 protocols signature profile = %q", shape.profile)
	}
	if err := validateRedirectIdentityForDecision(
		v52DecisionID, "SL-WAYLAND-PROTOCOLS-1_49", requestURL, destinationURL,
		http.StatusFound, expected,
	); err == nil {
		t.Fatal("historical Native V52 accepted the protocols signature query")
	}
	if shape := describeRedirectQueryForDecision(v52DecisionID, destinationURL); shape.profile != "OTHER" {
		t.Fatalf("historical Native V52 protocols signature profile = %q", shape.profile)
	}
	diagnostic := httpListedRedirectMismatchErrorForDecision(
		v52DecisionID, "SL-WAYLAND-PROTOCOLS-1_49", "SIG-WAYLAND-PROTOCOLS-1_49",
		1, 2, http.StatusFound, requestURL, destinationURL, expected,
	).Error()
	for _, field := range []string{
		"destination_query_exact_key_set=true",
		"destination_query_base_sigv4_profile=VALID",
		"destination_query_content_disposition_profile=ATTACHMENT_PROTOCOLS_SIGNATURE_FILENAME",
		"destination_query_content_type_profile=APPLICATION_PGP_SIGNATURE",
	} {
		if !strings.Contains(diagnostic, field) {
			t.Fatalf("protocols signature diagnostic %q lacks %q", diagnostic, field)
		}
	}
	for _, secret := range []string{
		query.Get("X-Amz-Credential"), query.Get("X-Amz-Date"),
		query.Get("X-Amz-Signature"), query.Get("X-Amz-Expires"),
	} {
		if strings.Contains(diagnostic, secret) {
			t.Fatalf("protocols signature diagnostic leaked query value %q", secret)
		}
	}
	mutations := []struct {
		name  string
		query url.Values
	}{
		{"algorithm", cloneURLValues(query, "X-Amz-Algorithm", "OTHER")},
		{"content-disposition", cloneURLValues(query, "response-content-disposition", `attachment; filename="wayland-protocols-1.49.tar.xz"`)},
		{"content-type", cloneURLValues(query, "response-content-type", "application/octet-stream")},
		{"extra-key", cloneURLValues(query, "extra", "value")},
	}
	duplicate := cloneURLValues(query, "X-Amz-Date", query.Get("X-Amz-Date"))
	duplicate["X-Amz-Date"] = append(duplicate["X-Amz-Date"], query.Get("X-Amz-Date"))
	mutations = append(mutations, struct {
		name  string
		query url.Values
	}{"duplicate-key", duplicate})
	for _, mutation := range mutations {
		t.Run(mutation.name, func(t *testing.T) {
			mutated, err := url.Parse(
				"https://fsn1.your-objectstorage.com" + destinationPath + "?" + mutation.query.Encode(),
			)
			if err != nil {
				t.Fatal(err)
			}
			if err := validateRedirectIdentityForDecision(
				decisionID, "SL-WAYLAND-PROTOCOLS-1_49", requestURL, mutated,
				http.StatusFound, expected,
			); err == nil {
				t.Fatal("Native V56 accepted a mutated protocols signature query")
			}
		})
	}
	wrongRequest, err := url.Parse("https://gitlab.freedesktop.org" + waylandProtocolsUploadPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := validateRedirectIdentityForDecision(
		decisionID, "SL-WAYLAND-PROTOCOLS-1_49", wrongRequest, destinationURL,
		http.StatusFound, expected,
	); err == nil {
		t.Fatal("Native V56 accepted the protocols signature query from the archive upload path")
	}
	if got := waylandResponseContentDispositionProfile(
		`attachment; filename="wayland-protocols-1.49.tar.xz"`,
	); got != "ATTACHMENT_PROTOCOLS_ARCHIVE_FILENAME" {
		t.Fatalf("protocols archive disposition profile = %q", got)
	}
}

func TestWaylandProtocolsSignatureRedirectAcceptsOnlyExactObservedTwoRedirects(t *testing.T) {
	source := sourceModel{sourceID: "SL-WAYLAND-PROTOCOLS-1_49"}
	object := map[string]any{
		"bytes":     json.Number("566"),
		"kind":      "SIGNATURE",
		"object_id": "SIG-WAYLAND-PROTOCOLS-1_49",
		"origin":    "https://gitlab.freedesktop.org",
		"path":      "/wayland/wayland-protocols/-/releases/1.49/downloads/wayland-protocols-1.49.tar.xz.sig",
		"sha256":    "b7ac08d3dc5ac88f7a29d4031b725f48dccd29d35f790a5f1de9b905d849bf3f",
	}
	host, path, redirects, ok := waylandSignatureRedirect(decisionID, source, object)
	if !ok || host != "fsn1.your-objectstorage.com" ||
		path != "/fdo-gitlab-uploads/%40hashed/09/c2/09c2a7bba8d858ad8cdcef6f5376da964432a866098797690c22fd25468a560f/2eef3050ed35526c58d0d361f7b822b2/wayland-protocols-1.49.tar.xz.sig" ||
		len(redirects) != 2 {
		t.Fatalf("active protocols signature redirect = host:%q path:%q rows:%#v ok:%t", host, path, redirects, ok)
	}
	want := map[string]any{
		"ordinal":          json.Number("0"),
		"status":           json.Number("302"),
		"source_host":      "gitlab.freedesktop.org",
		"destination_host": "gitlab.freedesktop.org",
		"destination_path": "/-/project/2891/uploads/2eef3050ed35526c58d0d361f7b822b2/wayland-protocols-1.49.tar.xz.sig",
	}
	if !reflect.DeepEqual(redirects[0], want) {
		t.Fatalf("protocols signature redirect row = %#v, want %#v", redirects[0], want)
	}
	wantSecond := map[string]any{
		"ordinal":          json.Number("1"),
		"status":           json.Number("302"),
		"source_host":      "gitlab.freedesktop.org",
		"destination_host": "fsn1.your-objectstorage.com",
		"destination_path": "/fdo-gitlab-uploads/%40hashed/09/c2/09c2a7bba8d858ad8cdcef6f5376da964432a866098797690c22fd25468a560f/2eef3050ed35526c58d0d361f7b822b2/wayland-protocols-1.49.tar.xz.sig",
	}
	if !reflect.DeepEqual(redirects[1], wantSecond) {
		t.Fatalf("protocols signature second redirect row = %#v, want %#v", redirects[1], wantSecond)
	}
	v51Host, v51Path, v51Redirects, ok := waylandSignatureRedirect(v51DecisionID, source, object)
	if !ok || v51Host != host || v51Path != path || !reflect.DeepEqual(v51Redirects, redirects) {
		t.Fatalf("historical V51 protocols signature redirect = host:%q path:%q rows:%#v ok:%t", v51Host, v51Path, v51Redirects, ok)
	}
	v50Host, v50Path, v50Redirects, ok := waylandSignatureRedirect(v50DecisionID, source, object)
	if !ok || v50Host != "gitlab.freedesktop.org" ||
		v50Path != "/-/project/2891/uploads/2eef3050ed35526c58d0d361f7b822b2/wayland-protocols-1.49.tar.xz.sig" ||
		len(v50Redirects) != 1 || !reflect.DeepEqual(v50Redirects[0], want) {
		t.Fatalf("historical V50 protocols signature redirect = host:%q path:%q rows:%#v ok:%t", v50Host, v50Path, v50Redirects, ok)
	}
	if _, _, _, ok := waylandSignatureRedirect(v49DecisionID, source, object); ok {
		t.Fatal("historical Native V49 inferred protocols signature redirects")
	}
	requestURL, _ := url.Parse(object["origin"].(string) + object["path"].(string))
	firstDestinationURL, _ := url.Parse("https://gitlab.freedesktop.org" + want["destination_path"].(string))
	terminalURL, _ := url.Parse("https://" + host + path)
	if err := validateRedirectIdentityForDecision(decisionID, source.sourceID, requestURL, firstDestinationURL, http.StatusFound, want); err != nil {
		t.Fatalf("first protocols signature redirect rejected: %v", err)
	}
	if err := validateRedirectIdentityForDecision(decisionID, source.sourceID, firstDestinationURL, terminalURL, http.StatusFound, wantSecond); err != nil {
		t.Fatalf("second protocols signature redirect rejected: %v", err)
	}
	for name, mutate := range map[string]func(*url.URL){
		"query":    func(value *url.URL) { value.RawQuery = "token=secret" },
		"userinfo": func(value *url.URL) { value.User = url.UserPassword("user", "secret") },
		"fragment": func(value *url.URL) { value.Fragment = "fragment" },
		"host":     func(value *url.URL) { value.Host = "example.com" },
		"path":     func(value *url.URL) { value.Path = "/other.sig" },
	} {
		t.Run("second redirect "+name, func(t *testing.T) {
			changed := *terminalURL
			mutate(&changed)
			if err := validateRedirectIdentityForDecision(decisionID, source.sourceID, firstDestinationURL, &changed, http.StatusFound, wantSecond); err == nil {
				t.Fatal("mutated second protocols signature redirect accepted")
			}
		})
	}
	for name, mutate := range map[string]func(map[string]any){
		"bytes":     func(value map[string]any) { value["bytes"] = json.Number("565") },
		"kind":      func(value map[string]any) { value["kind"] = "SOURCE_ARCHIVE" },
		"object ID": func(value map[string]any) { value["object_id"] = "SIG-OTHER" },
		"origin":    func(value map[string]any) { value["origin"] = "https://example.com" },
		"path":      func(value map[string]any) { value["path"] = "/other.sig" },
		"digest":    func(value map[string]any) { value["sha256"] = strings.Repeat("0", 64) },
	} {
		t.Run(name, func(t *testing.T) {
			changed := maps.Clone(object)
			mutate(changed)
			if _, _, _, ok := waylandSignatureRedirect(decisionID, source, changed); ok {
				t.Fatal("mutated protocols signature authority accepted")
			}
		})
	}
	wrongSource := source
	wrongSource.sourceID = "SL-OTHER"
	if _, _, _, ok := waylandSignatureRedirect(decisionID, wrongSource, object); ok {
		t.Fatal("wrong protocols signature source accepted")
	}
}

func TestWaylandSignatureRedirectAcceptsOnlyExactFrozenObject(t *testing.T) {
	const sourceID = "SL-WAYLAND-1_25"
	object := map[string]any{
		"bytes":     json.Number("566"),
		"kind":      "SIGNATURE",
		"object_id": "SIG-WAYLAND-1_25",
		"origin":    "https://gitlab.freedesktop.org",
		"path":      "/wayland/wayland/-/releases/1.25.0/downloads/wayland-1.25.0.tar.xz.sig",
		"sha256":    "2a951bebd73ebe55e202cfaecd64c07b2665dc25a00cba7629fda3d7e91c0e6f",
	}
	source := sourceModel{sourceID: sourceID}
	host, path, redirects, ok := waylandSignatureRedirect(decisionID, source, object)
	if !ok || host != "fsn1.your-objectstorage.com" ||
		path != "/fdo-gitlab-uploads/%40hashed/89/aa/89aa1e580023722db67646e8149eb246c748e180e34a1cf679ab0b41a416d904/3adc293987ec20e30e523a705a8ddeed/wayland-1.25.0.tar.xz.sig" ||
		len(redirects) != 2 {
		t.Fatalf("exact Wayland signature redirect = %q %q %#v %t", host, path, redirects, ok)
	}
	v42Host, v42Path, v42Redirects, accepted := waylandSignatureRedirect(v42DecisionID, source, object)
	if !accepted || v42Host != "gitlab.freedesktop.org" ||
		v42Path != "/-/project/121/uploads/3adc293987ec20e30e523a705a8ddeed/wayland-1.25.0.tar.xz.sig" ||
		len(v42Redirects) != 1 {
		t.Fatalf("historical Native V42 redirect = %q %q %#v %t", v42Host, v42Path, v42Redirects, accepted)
	}
	if _, _, _, accepted := waylandSignatureRedirect(v41DecisionID, source, object); accepted {
		t.Fatal("historical Native V41 recipe gained the V42 signature redirect")
	}
	expectedFirst, ok := redirects[0].(map[string]any)
	if !ok {
		t.Fatalf("redirect row = %#v", redirects[0])
	}
	expectedSecond, ok := redirects[1].(map[string]any)
	if !ok {
		t.Fatalf("redirect row = %#v", redirects[1])
	}
	requestURL, _ := url.Parse(object["origin"].(string) + object["path"].(string))
	firstDestinationURL, _ := url.Parse(
		"https://gitlab.freedesktop.org/-/project/121/uploads/3adc293987ec20e30e523a705a8ddeed/wayland-1.25.0.tar.xz.sig",
	)
	if err := validateRedirectIdentity(sourceID, requestURL, firstDestinationURL, http.StatusFound, expectedFirst); err != nil {
		t.Fatalf("first exact Wayland signature redirect identity rejected: %v", err)
	}
	destinationURL, _ := url.Parse("https://" + host + path)
	if err := validateRedirectIdentity(sourceID, firstDestinationURL, destinationURL, http.StatusFound, expectedSecond); err != nil {
		t.Fatalf("second exact Wayland signature redirect identity rejected: %v", err)
	}

	mutations := []struct {
		name   string
		source sourceModel
		object map[string]any
	}{
		{name: "source id", source: sourceModel{sourceID: "SL-OTHER"}, object: cloneMap(t, object)},
		{name: "object id", source: source, object: cloneMap(t, object)},
		{name: "origin", source: source, object: cloneMap(t, object)},
		{name: "path", source: source, object: cloneMap(t, object)},
		{name: "kind", source: source, object: cloneMap(t, object)},
		{name: "size", source: source, object: cloneMap(t, object)},
		{name: "digest", source: source, object: cloneMap(t, object)},
	}
	mutations[1].object["object_id"] = "SIG-OTHER"
	mutations[2].object["origin"] = "https://example.com"
	mutations[3].object["path"] = "/other.sig"
	mutations[4].object["kind"] = "SOURCE_ARCHIVE"
	mutations[5].object["bytes"] = json.Number("567")
	mutations[6].object["sha256"] = strings.Repeat("0", 64)
	for _, mutation := range mutations {
		t.Run(mutation.name, func(t *testing.T) {
			if _, _, _, accepted := waylandSignatureRedirect(decisionID, mutation.source, mutation.object); accepted {
				t.Fatal("mutated Wayland signature object accepted")
			}
		})
	}

	for name, mutate := range map[string]func(*url.URL){
		"query":    func(value *url.URL) { value.RawQuery = "token=secret" },
		"userinfo": func(value *url.URL) { value.User = url.UserPassword("user", "secret") },
		"fragment": func(value *url.URL) { value.Fragment = "fragment" },
		"host":     func(value *url.URL) { value.Host = "example.com" },
		"path":     func(value *url.URL) { value.Path = "/other.sig" },
	} {
		t.Run("first redirect "+name, func(t *testing.T) {
			changed := *firstDestinationURL
			mutate(&changed)
			if err := validateRedirectIdentity(sourceID, requestURL, &changed, http.StatusFound, expectedFirst); err == nil {
				t.Fatal("mutated first Wayland signature redirect accepted")
			}
		})
		t.Run("second redirect "+name, func(t *testing.T) {
			changed := *destinationURL
			mutate(&changed)
			if err := validateRedirectIdentity(sourceID, firstDestinationURL, &changed, http.StatusFound, expectedSecond); err == nil {
				t.Fatal("mutated second Wayland signature redirect accepted")
			}
		})
	}
}

func TestApplySourceCaptureHTTPHeadersUsesExactUserAgent(t *testing.T) {
	request, err := http.NewRequest(
		http.MethodGet,
		"https://libisl.sourceforge.io/isl-0.27.tar.xz",
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("User-Agent", "Go-http-client/1.1")
	applySourceCaptureHTTPHeaders(request)
	if got := request.Header.Get("User-Agent"); got != sourceCaptureUserAgent {
		t.Fatalf("User-Agent = %q, want %q", got, sourceCaptureUserAgent)
	}
	if got := request.Header.Get("Accept-Encoding"); got != "identity" {
		t.Fatalf("Accept-Encoding = %q, want identity", got)
	}
}

func TestRequireSealedInputRejectsRegularFileAndAcceptsReadOnlySealedMemfd(t *testing.T) {
	regular, err := os.CreateTemp(t.TempDir(), "regular")
	if err != nil {
		t.Fatal(err)
	}
	defer regular.Close()
	if err := requireSealedInputFD(int(regular.Fd())); err == nil {
		t.Fatal("unsealed regular file accepted")
	}
	name, _ := syscall.BytePtrFromString("sealed-input")
	const sysMemfdCreate = 319
	fd, _, errno := syscall.Syscall(sysMemfdCreate, uintptr(unsafe.Pointer(name)), 0x0002, 0)
	if errno != 0 {
		t.Skipf("memfd unavailable: %v", errno)
	}
	defer syscall.Close(int(fd))
	if _, err := syscall.Write(int(fd), []byte("sealed")); err != nil {
		t.Fatal(err)
	}
	seals := uintptr(fSealSeal | fSealShrink | fSealGrow | fSealWrite)
	if _, _, errno := syscall.Syscall(syscall.SYS_FCNTL, fd, 1033, seals); errno != 0 {
		t.Fatal(errno)
	}
	readOnly, err := os.Open("/proc/self/fd/" + strconv.Itoa(int(fd)))
	if err != nil {
		t.Fatal(err)
	}
	defer readOnly.Close()
	if err := requireSealedInputFD(int(readOnly.Fd())); err != nil {
		t.Fatal(err)
	}
}

func TestFrozenCABundleIdentityRejectsSealedTrustSubstitution(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "roadmapexec", "capsule", "ca", "ca-bundle.pem"))
	if err != nil {
		t.Fatal(err)
	}
	if len(raw) != frozenCABytes || digestBytes(raw) != frozenCASHA256 {
		t.Fatal("accepted WK-EXE-06 CA member drifted")
	}
	mutated := append([]byte(nil), raw...)
	mutated[len(mutated)-1] ^= 1
	if len(mutated) == frozenCABytes && digestBytes(mutated) == frozenCASHA256 {
		t.Fatal("CA mutation retained frozen identity")
	}
}

func TestParseRecipeVerifiesCompleteV11IdentityAndAcquisitionPlan(t *testing.T) {
	recipe := minimalRecipe(t)
	raw := canonicalForTest(t, recipe)
	parsed, err := parseRecipe(raw)
	if err != nil {
		t.Fatal(err)
	}
	if parsed.generation != 1 || len(parsed.sources) != 1 || parsed.sources[0].sourceID != "SL-RUST-1_97_1" {
		t.Fatalf("parsed recipe = %#v", parsed)
	}
	indented, err := json.MarshalIndent(recipe, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := parseRecipe(indented); err == nil || !strings.Contains(err.Error(), "NATIVE_SCHEMA_MISMATCH") {
		t.Fatalf("noncanonical recipe error = %v", err)
	}

	mutated := cloneMap(t, recipe)
	mutated["acquisition_plan"].(map[string]any)["literal_rows"].([]any)[0].(map[string]any)["ordinal"] = json.Number("1")
	plan := mutated["acquisition_plan"].(map[string]any)
	plan["plan_id"] = objectID("tetra.release.native-bootstrap-acquisition-plan.v1", plan, "plan_id")
	mutated["recipe_id"] = objectID("tetra.release.native-bootstrap-recipe.v3", mutated, "recipe_id")
	if _, err := parseRecipe(canonicalForTest(t, mutated)); err == nil || !strings.Contains(err.Error(), "SOURCE_ROW_IDENTITY_MISMATCH") {
		t.Fatalf("ordinal mutation error = %v", err)
	}

	mutated = cloneMap(t, recipe)
	mutated["command_registry"].(map[string]any)["registry_id"] = strings.Repeat("0", 64)
	mutated["recipe_id"] = objectID("tetra.release.native-bootstrap-recipe.v3", mutated, "recipe_id")
	if _, err := parseRecipe(canonicalForTest(t, mutated)); err == nil || !strings.Contains(err.Error(), "COMMAND_REGISTRY_MISMATCH") {
		t.Fatalf("registry mutation error = %v", err)
	}

	mutated = cloneMap(t, recipe)
	patchSet := mutated["patch_set"].(map[string]any)
	patch := patchSet["patches"].([]any)[0].(map[string]any)
	patch["positive_test_count"] = json.Number("2")
	patch["row_id"] = objectID("tetra.release.native-patch-row.v1", patch, "row_id")
	patchSet["ordered_rows_sha256"] = orderedDigest("tetra.release.native-patch-set.v1.ordered-rows", patchSet["patches"])
	patchSet["patch_set_id"] = objectID("tetra.release.native-patch-set.v1", patchSet, "patch_set_id")
	mutated["recipe_id"] = objectID("tetra.release.native-bootstrap-recipe.v3", mutated, "recipe_id")
	if _, err := parseRecipe(canonicalForTest(t, mutated)); err == nil || !strings.Contains(err.Error(), "NATIVE_SCHEMA_MISMATCH") {
		t.Fatalf("patch semantic mutation error = %v", err)
	}

	mutated = cloneMap(t, recipe)
	mutated["command_row_count"] = json.Number("1")
	mutated["command_rows"] = []any{map[string]any{}}
	mutated["recipe_id"] = objectID("tetra.release.native-bootstrap-recipe.v3", mutated, "recipe_id")
	if _, err := parseRecipe(canonicalForTest(t, mutated)); err == nil || !strings.Contains(err.Error(), "NATIVE_SCHEMA_MISMATCH") {
		t.Fatalf("nested command-row mutation error = %v", err)
	}

	mutated = cloneMap(t, recipe)
	rust := mutated["acquisition_plan"].(map[string]any)["literal_rows"].([]any)[0].(map[string]any)
	rust["source_id"] = "SL-RUST-UNRECOGNIZED"
	rust["row_id"] = objectID("tetra.release.native-bootstrap-source-row.v2", rust, "row_id")
	plan = mutated["acquisition_plan"].(map[string]any)
	plan["ordered_literal_rows_sha256"] = orderedDigest("tetra.release.native-bootstrap-acquisition-plan.v1.ordered-literal-rows", plan["literal_rows"])
	plan["plan_id"] = objectID("tetra.release.native-bootstrap-acquisition-plan.v1", plan, "plan_id")
	mutated["recipe_id"] = objectID("tetra.release.native-bootstrap-recipe.v3", mutated, "recipe_id")
	if _, err := parseRecipe(canonicalForTest(t, mutated)); err == nil || !strings.Contains(err.Error(), "RUST_SOURCE_IDENTITY_MISMATCH") {
		t.Fatalf("terminal Rust substitution error = %v", err)
	}

	mutated = cloneMap(t, recipe)
	rust = mutated["acquisition_plan"].(map[string]any)["literal_rows"].([]any)[0].(map[string]any)
	rust["authentication_objects"].([]any)[1].(map[string]any)["sha256"] = strings.Repeat("0", 64)
	rust["authentication_objects"].([]any)[1].(map[string]any)["row_id"] = objectID("tetra.release.authentication-object.v1", rust["authentication_objects"].([]any)[1].(map[string]any), "row_id")
	rust["row_id"] = objectID("tetra.release.native-bootstrap-source-row.v2", rust, "row_id")
	plan = mutated["acquisition_plan"].(map[string]any)
	plan["ordered_literal_rows_sha256"] = orderedDigest("tetra.release.native-bootstrap-acquisition-plan.v1.ordered-literal-rows", plan["literal_rows"])
	plan["plan_id"] = objectID("tetra.release.native-bootstrap-acquisition-plan.v1", plan, "plan_id")
	mutated["recipe_id"] = objectID("tetra.release.native-bootstrap-recipe.v3", mutated, "recipe_id")
	if _, err := parseRecipe(canonicalForTest(t, mutated)); err == nil || !strings.Contains(err.Error(), "RUST_SOURCE_IDENTITY_MISMATCH") {
		t.Fatalf("terminal Rust signature substitution error = %v", err)
	}
}

func TestParseCurrentNativeV14StaticRecipe(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "docs", "release", "v1_0", "native-bootstrap-recipe.v3.json"))
	if err != nil {
		t.Fatal(err)
	}
	recipe, err := parseRecipe(raw)
	if err != nil {
		t.Fatal(err)
	}
	if recipe.generation != 1 || len(recipe.sources) != 47 || len(recipe.rules) != 3 {
		t.Fatalf("static recipe closure = generation:%d sources:%d rules:%d", recipe.generation, len(recipe.sources), len(recipe.rules))
	}
	if recipe.sources[29].sourceID != "SL-RUST-1_97_1" {
		t.Fatalf("terminal Rust source row = %q", recipe.sources[29].sourceID)
	}
}

func TestParseCurrentNativeV16RecipeAsHistorical(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "docs", "release", "v1_0", "native-bootstrap-recipe.v4.json"))
	if err != nil {
		t.Fatal(err)
	}
	recipe, err := parseRecipe(raw)
	if err != nil {
		t.Fatal(err)
	}
	if recipe.generation != 2 || len(recipe.sources) != 47 || len(recipe.rules) != 3 {
		t.Fatalf("active recipe closure = generation:%d sources:%d rules:%d", recipe.generation, len(recipe.sources), len(recipe.rules))
	}
	if recipe.decisionID != "TD-010F-A8-PRODUCT-CAPSULE-V16" {
		t.Fatalf("historical recipe decision = %q", recipe.decisionID)
	}
}

func TestParseCurrentNativeV18RecipeAsHistorical(t *testing.T) {
	path := filepath.Join(
		"..", "..", "..", "docs", "release", "v1_0", "native-bootstrap-recipe.v5.json",
	)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	recipe, err := parseRecipe(raw)
	if err != nil {
		t.Fatal(err)
	}
	if recipe.generation != 3 || len(recipe.sources) != 47 || len(recipe.rules) != 3 {
		t.Fatalf("active recipe closure = generation:%d sources:%d rules:%d", recipe.generation, len(recipe.sources), len(recipe.rules))
	}
	if recipe.decisionID != "TD-010F-A8-PRODUCT-CAPSULE-V18" {
		t.Fatalf("active recipe decision = %q", recipe.decisionID)
	}
	const snapshotPrefix = "/archive/debian/20260715T000000Z/dists/bookworm/main/"
	for index, expected := range []struct {
		path, terminal string
	}{
		{
			snapshotPrefix + "binary-all/Packages.xz",
			"/file/3056ef668e719209f9a93014dd52c4a2e45fc400/" +
				"743228b0bd99db92c91c5c133952cea0ff0c93a2b5b47a058973f3cab40d6481",
		},
		{
			snapshotPrefix + "binary-amd64/Packages.xz",
			"/file/efe5b90ec48b9c017922c5aa4996807d0f044064/" +
				"9e0b5aabb2465b3d2e7a7fe27f9913846277833f7a2826e7767acccff5b588c5",
		},
		{
			snapshotPrefix + "source/Sources.xz",
			"/file/b5d2189a5f7dd344fab97d8e372bbb852c7644b9/" +
				"92d11a035571df011f06f28c61cb9825130ef1d92abb2f2e0525e8674dc44af8",
		},
	} {
		source := recipe.sources[index]
		if source.path != expected.path ||
			source.terminalPath != expected.terminal ||
			len(source.value["redirects"].([]any)) != 1 {
			t.Fatalf("Debian source %d = path:%q terminal:%q", index, source.path, source.terminalPath)
		}
	}
	terminal, redirects, err := debianInReleaseRedirect(&recipe)
	inReleaseTerminal := "/file/736a99b8b096598d48c438eb356bd074fecfbf23/" + "InRelease"
	if err != nil || terminal != inReleaseTerminal || len(redirects) != 1 {
		t.Fatalf("Debian InRelease redirect = %q %#v %v", terminal, redirects, err)
	}
}

func TestParseCurrentNativeV20RecipeAsHistorical(t *testing.T) {
	path := filepath.Join(
		"..", "..", "..", "docs", "release", "v1_0", "native-bootstrap-recipe.v6.json",
	)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	recipe, err := parseRecipe(raw)
	if err != nil {
		t.Fatal(err)
	}
	if recipe.generation != 4 || len(recipe.sources) != 47 || len(recipe.rules) != 3 {
		t.Fatalf("active recipe closure = generation:%d sources:%d rules:%d", recipe.generation, len(recipe.sources), len(recipe.rules))
	}
	if recipe.decisionID != "TD-010F-A8-PRODUCT-CAPSULE-V20" {
		t.Fatalf("active recipe decision = %q", recipe.decisionID)
	}
	var live *sourceModel
	for index := range recipe.sources {
		if recipe.sources[index].sourceID == "SL-LIVE-BOOTSTRAP-9A268C4C" {
			live = &recipe.sources[index]
			break
		}
	}
	if live == nil ||
		stringValue(live.value, "vcs_ref") != "9a268c4c39cae952b268bc86da342be2175f03d4" ||
		stringValue(live.value, "peeled_commit") != "9a268c4c39cae952b268bc86da342be2175f03d4" ||
		stringValue(live.value, "tree") != "a1cdd49e41776ce150b790fe18f93c7611a142ae" {
		t.Fatalf("active live-bootstrap VCS identity = %#v", live)
	}
	mutated := cloneMap(t, live.value)
	mutated["vcs_ref"] = "1111111111111111111111111111111111111111"
	mutated["row_id"] = objectID(
		"tetra.release.native-bootstrap-source-row.v2", mutated, "row_id",
	)
	if _, err := parseSource(mutated, live.ordinal); err == nil ||
		!strings.Contains(err.Error(), "mixed Git absence") {
		t.Fatalf("mismatched direct-commit identity error = %v", err)
	}
}

func TestParseActiveCurrentNativeV31Recipe(t *testing.T) {
	path := filepath.Join(
		"..", "..", "..", "docs", "release", "v1_0", "native-bootstrap-recipe.v17.json",
	)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	recipe, err := parseRecipe(raw)
	if err != nil {
		t.Fatal(err)
	}
	if recipe.generation != 15 || len(recipe.sources) != 47 || len(recipe.rules) != 3 {
		t.Fatalf(
			"historical V31 recipe closure = generation:%d sources:%d rules:%d",
			recipe.generation,
			len(recipe.sources),
			len(recipe.rules),
		)
	}
	if recipe.decisionID != "TD-010F-A8-PRODUCT-CAPSULE-V31" {
		t.Fatalf("historical V31 recipe decision = %q", recipe.decisionID)
	}
}

func TestParseHistoricalNativeV32Recipe(t *testing.T) {
	path := filepath.Join(
		"..", "..", "..", "docs", "release", "v1_0", "native-bootstrap-recipe.v18.json",
	)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	recipe, err := parseRecipe(raw)
	if err != nil {
		t.Fatal(err)
	}
	if recipe.generation != 16 || len(recipe.sources) != 47 || len(recipe.rules) != 3 {
		t.Fatalf("historical V32 recipe closure = generation:%d sources:%d rules:%d", recipe.generation, len(recipe.sources), len(recipe.rules))
	}
	if recipe.decisionID != "TD-010F-A8-PRODUCT-CAPSULE-V32" {
		t.Fatalf("historical V32 recipe decision = %q", recipe.decisionID)
	}
	var mrustc *sourceModel
	for index := range recipe.sources {
		if recipe.sources[index].sourceID == "SL-MRUSTC-0_12_0" {
			mrustc = &recipe.sources[index]
			break
		}
	}
	if mrustc == nil ||
		stringValue(mrustc.value, "vcs_ref") != "2d14b09a7e75166bec4413f48f61e3b3cd4de8ca" ||
		stringValue(mrustc.value, "peeled_commit") != "2d14b09a7e75166bec4413f48f61e3b3cd4de8ca" ||
		stringValue(mrustc.value, "tree") != "7a2135bf0768053832312e17c2568005f61d9dec" {
		t.Fatalf("active MRustC VCS identity = %#v", mrustc)
	}
}

func TestParseHistoricalNativeV33Recipe(t *testing.T) {
	path := filepath.Join(
		"..", "..", "..", "docs", "release", "v1_0", "native-bootstrap-recipe.v19.json",
	)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	recipe, err := parseRecipe(raw)
	if err != nil {
		t.Fatal(err)
	}
	if recipe.generation != 17 || len(recipe.sources) != 47 || len(recipe.rules) != 3 {
		t.Fatalf("historical V33 recipe closure = generation:%d sources:%d rules:%d", recipe.generation, len(recipe.sources), len(recipe.rules))
	}
	if recipe.decisionID != "TD-010F-A8-PRODUCT-CAPSULE-V33" {
		t.Fatalf("historical V33 recipe decision = %q", recipe.decisionID)
	}
}

func TestParseHistoricalNativeV41Recipe(t *testing.T) {
	path := filepath.Join(
		"..", "..", "..", "docs", "release", "v1_0", "native-bootstrap-recipe.v27.json",
	)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	recipe, err := parseRecipe(raw)
	if err != nil {
		t.Fatal(err)
	}
	if recipe.generation != 25 || len(recipe.sources) != 47 || len(recipe.rules) != 3 {
		t.Fatalf("historical recipe closure = generation:%d sources:%d rules:%d", recipe.generation, len(recipe.sources), len(recipe.rules))
	}
	if recipe.decisionID != "TD-010F-A8-PRODUCT-CAPSULE-V41" {
		t.Fatalf("historical recipe decision = %q", recipe.decisionID)
	}
}

func TestParseHistoricalNativeV42Recipe(t *testing.T) {
	path := filepath.Join(
		"..", "..", "..", "docs", "release", "v1_0", "native-bootstrap-recipe.v28.json",
	)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	recipe, err := parseRecipe(raw)
	if err != nil {
		t.Fatal(err)
	}
	if recipe.generation != 26 || len(recipe.sources) != 47 || len(recipe.rules) != 3 {
		t.Fatalf("historical recipe closure = generation:%d sources:%d rules:%d", recipe.generation, len(recipe.sources), len(recipe.rules))
	}
	if recipe.decisionID != "TD-010F-A8-PRODUCT-CAPSULE-V42" {
		t.Fatalf("historical recipe decision = %q", recipe.decisionID)
	}
}

func TestParseHistoricalNativeV43Recipe(t *testing.T) {
	path := filepath.Join(
		"..", "..", "..", "docs", "release", "v1_0", "native-bootstrap-recipe.v29.json",
	)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	recipe, err := parseRecipe(raw)
	if err != nil {
		t.Fatal(err)
	}
	if recipe.generation != 27 || len(recipe.sources) != 47 || len(recipe.rules) != 3 {
		t.Fatalf("historical recipe closure = generation:%d sources:%d rules:%d", recipe.generation, len(recipe.sources), len(recipe.rules))
	}
	if recipe.decisionID != "TD-010F-A8-PRODUCT-CAPSULE-V43" {
		t.Fatalf("historical recipe decision = %q", recipe.decisionID)
	}
}

func TestParseHistoricalNativeV44Recipe(t *testing.T) {
	path := filepath.Join(
		"..", "..", "..", "docs", "release", "v1_0", "native-bootstrap-recipe.v30.json",
	)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	recipe, err := parseRecipe(raw)
	if err != nil {
		t.Fatal(err)
	}
	if recipe.generation != 28 || len(recipe.sources) != 47 || len(recipe.rules) != 3 {
		t.Fatalf("historical recipe closure = generation:%d sources:%d rules:%d", recipe.generation, len(recipe.sources), len(recipe.rules))
	}
	if recipe.decisionID != "TD-010F-A8-PRODUCT-CAPSULE-V44" {
		t.Fatalf("historical recipe decision = %q", recipe.decisionID)
	}
}

func TestParseHistoricalNativeV45Recipe(t *testing.T) {
	path := filepath.Join(
		"..", "..", "..", "docs", "release", "v1_0", "native-bootstrap-recipe.v31.json",
	)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	recipe, err := parseRecipe(raw)
	if err != nil {
		t.Fatal(err)
	}
	if recipe.generation != 29 || len(recipe.sources) != 47 || len(recipe.rules) != 3 {
		t.Fatalf("historical recipe closure = generation:%d sources:%d rules:%d", recipe.generation, len(recipe.sources), len(recipe.rules))
	}
	if recipe.decisionID != "TD-010F-A8-PRODUCT-CAPSULE-V45" {
		t.Fatalf("historical recipe decision = %q", recipe.decisionID)
	}
}

func TestParseHistoricalNativeV46Recipe(t *testing.T) {
	path := filepath.Join(
		"..", "..", "..", "docs", "release", "v1_0", "native-bootstrap-recipe.v32.json",
	)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	recipe, err := parseRecipe(raw)
	if err != nil {
		t.Fatal(err)
	}
	if recipe.generation != 30 || len(recipe.sources) != 47 || len(recipe.rules) != 3 {
		t.Fatalf("historical recipe closure = generation:%d sources:%d rules:%d", recipe.generation, len(recipe.sources), len(recipe.rules))
	}
	if recipe.decisionID != "TD-010F-A8-PRODUCT-CAPSULE-V46" {
		t.Fatalf("historical recipe decision = %q", recipe.decisionID)
	}
}

func TestParseHistoricalNativeV47Recipe(t *testing.T) {
	path := filepath.Join(
		"..", "..", "..", "docs", "release", "v1_0", "native-bootstrap-recipe.v33.json",
	)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	recipe, err := parseRecipe(raw)
	if err != nil {
		t.Fatal(err)
	}
	if recipe.generation != 31 || len(recipe.sources) != 47 || len(recipe.rules) != 3 {
		t.Fatalf("historical recipe closure = generation:%d sources:%d rules:%d", recipe.generation, len(recipe.sources), len(recipe.rules))
	}
	if recipe.decisionID != "TD-010F-A8-PRODUCT-CAPSULE-V47" {
		t.Fatalf("historical recipe decision = %q", recipe.decisionID)
	}
}

func TestParseHistoricalNativeV48Recipe(t *testing.T) {
	path := filepath.Join(
		"..", "..", "..", "docs", "release", "v1_0", "native-bootstrap-recipe.v34.json",
	)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	recipe, err := parseRecipe(raw)
	if err != nil {
		t.Fatal(err)
	}
	if recipe.generation != 32 || len(recipe.sources) != 47 || len(recipe.rules) != 3 {
		t.Fatalf("historical recipe closure = generation:%d sources:%d rules:%d", recipe.generation, len(recipe.sources), len(recipe.rules))
	}
	if recipe.decisionID != "TD-010F-A8-PRODUCT-CAPSULE-V48" {
		t.Fatalf("historical recipe decision = %q", recipe.decisionID)
	}
}

func TestParseHistoricalNativeV49Recipe(t *testing.T) {
	path := filepath.Join(
		"..", "..", "..", "docs", "release", "v1_0", "native-bootstrap-recipe.v35.json",
	)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	recipe, err := parseRecipe(raw)
	if err != nil {
		t.Fatal(err)
	}
	if recipe.generation != 33 || len(recipe.sources) != 47 || len(recipe.rules) != 3 {
		t.Fatalf("historical recipe closure = generation:%d sources:%d rules:%d", recipe.generation, len(recipe.sources), len(recipe.rules))
	}
	if recipe.decisionID != "TD-010F-A8-PRODUCT-CAPSULE-V49" {
		t.Fatalf("historical recipe decision = %q", recipe.decisionID)
	}
}

func TestParseHistoricalNativeV50Recipe(t *testing.T) {
	path := filepath.Join(
		"..", "..", "..", "docs", "release", "v1_0", "native-bootstrap-recipe.v36.json",
	)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	recipe, err := parseRecipe(raw)
	if err != nil {
		t.Fatal(err)
	}
	if recipe.generation != 34 || len(recipe.sources) != 47 || len(recipe.rules) != 3 {
		t.Fatalf("historical recipe closure = generation:%d sources:%d rules:%d", recipe.generation, len(recipe.sources), len(recipe.rules))
	}
	if recipe.decisionID != "TD-010F-A8-PRODUCT-CAPSULE-V50" {
		t.Fatalf("historical recipe decision = %q", recipe.decisionID)
	}
}

func TestParseHistoricalNativeV51Recipe(t *testing.T) {
	path := filepath.Join(
		"..", "..", "..", "docs", "release", "v1_0", "native-bootstrap-recipe.v37.json",
	)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	recipe, err := parseRecipe(raw)
	if err != nil {
		t.Fatal(err)
	}
	if recipe.generation != 35 || len(recipe.sources) != 47 || len(recipe.rules) != 3 {
		t.Fatalf("historical recipe closure = generation:%d sources:%d rules:%d", recipe.generation, len(recipe.sources), len(recipe.rules))
	}
	if recipe.decisionID != "TD-010F-A8-PRODUCT-CAPSULE-V51" {
		t.Fatalf("historical recipe decision = %q", recipe.decisionID)
	}
}

func TestParseHistoricalNativeV52Recipe(t *testing.T) {
	path := filepath.Join(
		"..", "..", "..", "docs", "release", "v1_0", "native-bootstrap-recipe.v38.json",
	)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	recipe, err := parseRecipe(raw)
	if err != nil {
		t.Fatal(err)
	}
	if recipe.generation != 36 || len(recipe.sources) != 47 || len(recipe.rules) != 3 {
		t.Fatalf("historical recipe closure = generation:%d sources:%d rules:%d", recipe.generation, len(recipe.sources), len(recipe.rules))
	}
	if recipe.decisionID != "TD-010F-A8-PRODUCT-CAPSULE-V52" {
		t.Fatalf("historical recipe decision = %q", recipe.decisionID)
	}
}

func TestParseHistoricalNativeV53Recipe(t *testing.T) {
	path := filepath.Join(
		"..", "..", "..", "docs", "release", "v1_0", "native-bootstrap-recipe.v39.json",
	)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	recipe, err := parseRecipe(raw)
	if err != nil {
		t.Fatal(err)
	}
	if recipe.generation != 37 || len(recipe.sources) != 47 || len(recipe.rules) != 3 {
		t.Fatalf("historical recipe closure = generation:%d sources:%d rules:%d", recipe.generation, len(recipe.sources), len(recipe.rules))
	}
	if recipe.decisionID != "TD-010F-A8-PRODUCT-CAPSULE-V53" {
		t.Fatalf("historical recipe decision = %q", recipe.decisionID)
	}
}

func TestParseHistoricalNativeV54Recipe(t *testing.T) {
	path := filepath.Join(
		"..", "..", "..", "docs", "release", "v1_0", "native-bootstrap-recipe.v40.json",
	)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	recipe, err := parseRecipe(raw)
	if err != nil {
		t.Fatal(err)
	}
	if recipe.generation != 38 || len(recipe.sources) != 47 || len(recipe.rules) != 3 {
		t.Fatalf("historical recipe closure = generation:%d sources:%d rules:%d", recipe.generation, len(recipe.sources), len(recipe.rules))
	}
	if recipe.decisionID != "TD-010F-A8-PRODUCT-CAPSULE-V54" {
		t.Fatalf("historical recipe decision = %q", recipe.decisionID)
	}
}

func TestParseHistoricalNativeV55Recipe(t *testing.T) {
	path := filepath.Join(
		"..", "..", "..", "docs", "release", "v1_0", "native-bootstrap-recipe.v41.json",
	)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	recipe, err := parseRecipe(raw)
	if err != nil {
		t.Fatal(err)
	}
	if recipe.generation != 39 || len(recipe.sources) != 47 || len(recipe.rules) != 3 {
		t.Fatalf("historical recipe closure = generation:%d sources:%d rules:%d", recipe.generation, len(recipe.sources), len(recipe.rules))
	}
	if recipe.decisionID != "TD-010F-A8-PRODUCT-CAPSULE-V55" {
		t.Fatalf("historical recipe decision = %q", recipe.decisionID)
	}
}

func TestParseHistoricalNativeV56Recipe(t *testing.T) {
	path := filepath.Join(
		"..", "..", "..", "docs", "release", "v1_0", "native-bootstrap-recipe.v42.json",
	)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	recipe, err := parseRecipe(raw)
	if err != nil {
		t.Fatal(err)
	}
	if recipe.generation != 40 || len(recipe.sources) != 47 || len(recipe.rules) != 3 {
		t.Fatalf("historical recipe closure = generation:%d sources:%d rules:%d", recipe.generation, len(recipe.sources), len(recipe.rules))
	}
	if recipe.decisionID != "TD-010F-A8-PRODUCT-CAPSULE-V56" {
		t.Fatalf("historical recipe decision = %q", recipe.decisionID)
	}
}

func TestParseHistoricalNativeV57Recipe(t *testing.T) {
	path := filepath.Join(
		"..", "..", "..", "docs", "release", "v1_0", "native-bootstrap-recipe.v43.json",
	)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	recipe, err := parseRecipe(raw)
	if err != nil {
		t.Fatal(err)
	}
	if recipe.generation != 41 || len(recipe.sources) != 47 || len(recipe.rules) != 3 {
		t.Fatalf("historical recipe closure = generation:%d sources:%d rules:%d", recipe.generation, len(recipe.sources), len(recipe.rules))
	}
	if recipe.decisionID != "TD-010F-A8-PRODUCT-CAPSULE-V57" {
		t.Fatalf("historical recipe decision = %q", recipe.decisionID)
	}
}

func TestParseHistoricalNativeV58Recipe(t *testing.T) {
	path := filepath.Join(
		"..", "..", "..", "docs", "release", "v1_0", "native-bootstrap-recipe.v44.json",
	)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	recipe, err := parseRecipe(raw)
	if err != nil {
		t.Fatal(err)
	}
	if recipe.generation != 42 || len(recipe.sources) != 47 || len(recipe.rules) != 3 {
		t.Fatalf("historical recipe closure = generation:%d sources:%d rules:%d", recipe.generation, len(recipe.sources), len(recipe.rules))
	}
	if recipe.decisionID != "TD-010F-A8-PRODUCT-CAPSULE-V58" {
		t.Fatalf("historical recipe decision = %q", recipe.decisionID)
	}
}

func TestParseHistoricalNativeV59Recipe(t *testing.T) {
	path := filepath.Join(
		"..", "..", "..", "docs", "release", "v1_0", "native-bootstrap-recipe.v45.json",
	)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	recipe, err := parseRecipe(raw)
	if err != nil {
		t.Fatal(err)
	}
	if recipe.generation != 43 || len(recipe.sources) != 47 || len(recipe.rules) != 3 {
		t.Fatalf("historical recipe closure = generation:%d sources:%d rules:%d", recipe.generation, len(recipe.sources), len(recipe.rules))
	}
	if recipe.decisionID != "TD-010F-A8-PRODUCT-CAPSULE-V59" {
		t.Fatalf("historical recipe decision = %q", recipe.decisionID)
	}
	parameters := recipe.rules[1]["parameters"].([]any)
	if len(parameters) != 7 || parameters[6] != "archive_root="+liveBootstrapArchiveRoot {
		t.Fatalf("historical live-bootstrap parameters = %#v", parameters)
	}
}

func TestParseHistoricalNativeV60Recipe(t *testing.T) {
	path := filepath.Join(
		"..", "..", "..", "docs", "release", "v1_0", "native-bootstrap-recipe.v46.json",
	)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	recipe, err := parseRecipe(raw)
	if err != nil {
		t.Fatal(err)
	}
	if recipe.generation != 44 || len(recipe.sources) != 47 || len(recipe.rules) != 3 {
		t.Fatalf("historical recipe closure = generation:%d sources:%d rules:%d", recipe.generation, len(recipe.sources), len(recipe.rules))
	}
	if recipe.decisionID != "TD-010F-A8-PRODUCT-CAPSULE-V60" {
		t.Fatalf("historical recipe decision = %q", recipe.decisionID)
	}
	debianParameters := recipe.rules[0]["parameters"].([]any)
	if len(debianParameters) != 9 || debianParameters[8] != "package_redirect_policy=EXACT_SNAPSHOT_FILE_SHA1_BASENAME_V1" {
		t.Fatalf("historical Debian parameters = %#v", debianParameters)
	}
	liveParameters := recipe.rules[1]["parameters"].([]any)
	if len(liveParameters) != 7 || liveParameters[6] != "archive_root="+liveBootstrapArchiveRoot {
		t.Fatalf("historical live-bootstrap parameters = %#v", liveParameters)
	}
}

func TestParseHistoricalNativeV61Recipe(t *testing.T) {
	path := filepath.Join(
		"..", "..", "..", "docs", "release", "v1_0", "native-bootstrap-recipe.v47.json",
	)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	recipe, err := parseRecipe(raw)
	if err != nil {
		t.Fatal(err)
	}
	if recipe.generation != 45 || len(recipe.sources) != 47 || len(recipe.rules) != 3 {
		t.Fatalf("historical recipe closure = generation:%d sources:%d rules:%d", recipe.generation, len(recipe.sources), len(recipe.rules))
	}
	if recipe.decisionID != "TD-010F-A8-PRODUCT-CAPSULE-V61" {
		t.Fatalf("historical recipe decision = %q", recipe.decisionID)
	}
	debianParameters := recipe.rules[0]["parameters"].([]any)
	if len(debianParameters) != 9 || debianParameters[8] != "package_redirect_policy=EXACT_SNAPSHOT_FILE_SHA1_BASENAME_V1" {
		t.Fatalf("historical Debian parameters = %#v", debianParameters)
	}
	liveParameters := recipe.rules[1]["parameters"].([]any)
	if len(liveParameters) != 7 || liveParameters[6] != "archive_root="+liveBootstrapArchiveRoot {
		t.Fatalf("historical live-bootstrap parameters = %#v", liveParameters)
	}
}

func TestParseActiveCurrentNativeV62Recipe(t *testing.T) {
	path := filepath.Join(
		"..", "..", "..", "docs", "release", "v1_0", "native-bootstrap-recipe.v48.json",
	)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	recipe, err := parseActiveRecipe(raw)
	if err != nil {
		t.Fatal(err)
	}
	if recipe.generation != 46 || len(recipe.sources) != 47 || len(recipe.rules) != 3 {
		t.Fatalf("active recipe closure = generation:%d sources:%d rules:%d", recipe.generation, len(recipe.sources), len(recipe.rules))
	}
	if recipe.decisionID != "TD-010F-A8-PRODUCT-CAPSULE-V62" {
		t.Fatalf("active recipe decision = %q", recipe.decisionID)
	}
	debianParameters := recipe.rules[0]["parameters"].([]any)
	if len(debianParameters) != 9 || debianParameters[8] != "package_redirect_policy=EXACT_SNAPSHOT_FILE_SHA1_BASENAME_V1" {
		t.Fatalf("active Debian parameters = %#v", debianParameters)
	}
	liveParameters := recipe.rules[1]["parameters"].([]any)
	if len(liveParameters) != 7 || liveParameters[6] != "archive_root="+liveBootstrapArchiveRoot {
		t.Fatalf("active live-bootstrap parameters = %#v", liveParameters)
	}
}

func TestParseHistoricalNativeV40Recipe(t *testing.T) {
	path := filepath.Join(
		"..", "..", "..", "docs", "release", "v1_0", "native-bootstrap-recipe.v26.json",
	)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	recipe, err := parseRecipe(raw)
	if err != nil {
		t.Fatal(err)
	}
	if recipe.generation != 24 || recipe.decisionID != v40DecisionID {
		t.Fatalf("historical V40 recipe = generation:%d decision:%q", recipe.generation, recipe.decisionID)
	}
}

func TestParseHistoricalNativeV39Recipe(t *testing.T) {
	path := filepath.Join(
		"..", "..", "..", "docs", "release", "v1_0", "native-bootstrap-recipe.v25.json",
	)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	recipe, err := parseRecipe(raw)
	if err != nil {
		t.Fatal(err)
	}
	if recipe.generation != 23 || recipe.decisionID != v39DecisionID {
		t.Fatalf("historical V39 recipe = generation:%d decision:%q", recipe.generation, recipe.decisionID)
	}
}

func TestParseHistoricalNativeV38Recipe(t *testing.T) {
	path := filepath.Join(
		"..", "..", "..", "docs", "release", "v1_0", "native-bootstrap-recipe.v24.json",
	)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	recipe, err := parseRecipe(raw)
	if err != nil {
		t.Fatal(err)
	}
	if recipe.generation != 22 || recipe.decisionID != v38DecisionID {
		t.Fatalf("historical V38 recipe = generation:%d decision:%q", recipe.generation, recipe.decisionID)
	}
}

func TestParseHistoricalNativeV37Recipe(t *testing.T) {
	path := filepath.Join(
		"..", "..", "..", "docs", "release", "v1_0", "native-bootstrap-recipe.v23.json",
	)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	recipe, err := parseRecipe(raw)
	if err != nil {
		t.Fatal(err)
	}
	if recipe.generation != 21 || recipe.decisionID != v37DecisionID {
		t.Fatalf("historical V37 recipe = generation:%d decision:%q", recipe.generation, recipe.decisionID)
	}
}

func TestParseHistoricalNativeV36Recipe(t *testing.T) {
	path := filepath.Join(
		"..", "..", "..", "docs", "release", "v1_0", "native-bootstrap-recipe.v22.json",
	)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	recipe, err := parseRecipe(raw)
	if err != nil {
		t.Fatal(err)
	}
	if recipe.generation != 20 || recipe.decisionID != v36DecisionID {
		t.Fatalf("historical V36 recipe = generation:%d decision:%q", recipe.generation, recipe.decisionID)
	}
}

func TestParseHistoricalNativeV35Recipe(t *testing.T) {
	path := filepath.Join(
		"..", "..", "..", "docs", "release", "v1_0", "native-bootstrap-recipe.v21.json",
	)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	recipe, err := parseRecipe(raw)
	if err != nil {
		t.Fatal(err)
	}
	if recipe.generation != 19 || len(recipe.sources) != 47 || len(recipe.rules) != 3 {
		t.Fatalf("historical V35 recipe closure = generation:%d sources:%d rules:%d", recipe.generation, len(recipe.sources), len(recipe.rules))
	}
	if recipe.decisionID != "TD-010F-A8-PRODUCT-CAPSULE-V35" {
		t.Fatalf("historical V35 recipe decision = %q", recipe.decisionID)
	}
}

func TestParseHistoricalNativeV34Recipe(t *testing.T) {
	path := filepath.Join(
		"..", "..", "..", "docs", "release", "v1_0", "native-bootstrap-recipe.v20.json",
	)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	recipe, err := parseRecipe(raw)
	if err != nil {
		t.Fatal(err)
	}
	if recipe.generation != 18 || len(recipe.sources) != 47 || len(recipe.rules) != 3 {
		t.Fatalf("historical V34 recipe closure = generation:%d sources:%d rules:%d", recipe.generation, len(recipe.sources), len(recipe.rules))
	}
	if recipe.decisionID != "TD-010F-A8-PRODUCT-CAPSULE-V34" {
		t.Fatalf("historical V34 recipe decision = %q", recipe.decisionID)
	}
}

func TestParseHistoricalNativeV30Recipe(t *testing.T) {
	path := filepath.Join(
		"..", "..", "..", "docs", "release", "v1_0", "native-bootstrap-recipe.v16.json",
	)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	recipe, err := parseRecipe(raw)
	if err != nil {
		t.Fatal(err)
	}
	if recipe.generation != 14 || len(recipe.sources) != 47 || len(recipe.rules) != 3 {
		t.Fatalf(
			"historical recipe closure = generation:%d sources:%d rules:%d",
			recipe.generation,
			len(recipe.sources),
			len(recipe.rules),
		)
	}
	if recipe.decisionID != "TD-010F-A8-PRODUCT-CAPSULE-V30" {
		t.Fatalf("historical recipe decision = %q", recipe.decisionID)
	}
	var glibc *sourceModel
	for index := range recipe.sources {
		if recipe.sources[index].sourceID == "SL-GLIBC-GIT-1C9988E" {
			glibc = &recipe.sources[index]
			break
		}
	}
	if glibc == nil || glibc.origin != "https://gitlab.com" ||
		glibc.path != "/x86-glibc/glibc.git" || glibc.terminalHost != "gitlab.com" ||
		glibc.terminalPath != "/x86-glibc/glibc.git" ||
		stringValue(glibc.value, "vcs_repository") != "https://gitlab.com/x86-glibc/glibc.git" ||
		stringValue(glibc.value, "tag_object") != "5d3654a1b7dccb7959df975ab26868612dbcd24e" ||
		stringValue(glibc.value, "peeled_commit") != "1c9988e52540c844928c6d93ff45305adc2c24a0" ||
		stringValue(glibc.value, "tree") != "0fa358553eb3ed41bbebeea5ea153b53b63b75d3" {
		t.Fatalf("historical glibc mirror identity = %#v", glibc)
	}
}

func TestParseHistoricalNativeV24Recipe(t *testing.T) {
	path := filepath.Join(
		"..", "..", "..", "docs", "release", "v1_0", "native-bootstrap-recipe.v10.json",
	)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	recipe, err := parseRecipe(raw)
	if err != nil {
		t.Fatal(err)
	}
	if recipe.generation != 8 || recipe.decisionID != v24DecisionID {
		t.Fatalf(
			"historical V24 recipe = generation:%d decision:%q",
			recipe.generation, recipe.decisionID,
		)
	}
}

func TestParseHistoricalNativeV23Recipe(t *testing.T) {
	path := filepath.Join(
		"..", "..", "..", "docs", "release", "v1_0", "native-bootstrap-recipe.v9.json",
	)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	recipe, err := parseRecipe(raw)
	if err != nil {
		t.Fatal(err)
	}
	if recipe.generation != 7 || recipe.decisionID != v23DecisionID {
		t.Fatalf(
			"historical V23 recipe = generation:%d decision:%q",
			recipe.generation, recipe.decisionID,
		)
	}
}

func TestParseHistoricalNativeV22Recipe(t *testing.T) {
	path := filepath.Join(
		"..", "..", "..", "docs", "release", "v1_0", "native-bootstrap-recipe.v8.json",
	)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	recipe, err := parseRecipe(raw)
	if err != nil {
		t.Fatal(err)
	}
	if recipe.generation != 6 || recipe.decisionID != v22DecisionID {
		t.Fatalf(
			"historical V22 recipe = generation:%d decision:%q",
			recipe.generation, recipe.decisionID,
		)
	}
}

func TestParseHistoricalNativeV21Recipe(t *testing.T) {
	path := filepath.Join(
		"..", "..", "..", "docs", "release", "v1_0", "native-bootstrap-recipe.v7.json",
	)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	recipe, err := parseRecipe(raw)
	if err != nil {
		t.Fatal(err)
	}
	if recipe.generation != 5 || recipe.decisionID != v21DecisionID {
		t.Fatalf(
			"historical V21 recipe = generation:%d decision:%q",
			recipe.generation, recipe.decisionID,
		)
	}
}

func TestParseRecipeRejectsMixedV11LiteralSourceRowUnionArms(t *testing.T) {
	tests := map[string]func(map[string]any){
		"selected row": func(row map[string]any) {
			row["selected_row_size"] = json.Number("4")
			row["selected_row_sha256"] = nil
		},
		"index locator": func(row map[string]any) {
			row["index_origin"] = "https://example.invalid"
			row["index_path"] = ""
		},
		"VCS locator": func(row map[string]any) {
			row["vcs_repository"] = "https://example.invalid/repository.git"
			row["vcs_ref"] = ""
		},
		"Git object triple": func(row map[string]any) {
			row["tag_object"] = strings.Repeat("a", 40)
			row["peeled_commit"] = ""
			row["tree"] = ""
		},
	}
	for name, mutate := range tests {
		t.Run(name, func(t *testing.T) {
			recipe := minimalRecipe(t)
			row := recipe["acquisition_plan"].(map[string]any)["literal_rows"].([]any)[0].(map[string]any)
			mutate(row)
			row["row_id"] = objectID("tetra.release.native-bootstrap-source-row.v2", row, "row_id")
			plan := recipe["acquisition_plan"].(map[string]any)
			plan["ordered_literal_rows_sha256"] = orderedDigest("tetra.release.native-bootstrap-acquisition-plan.v1.ordered-literal-rows", plan["literal_rows"])
			plan["plan_id"] = objectID("tetra.release.native-bootstrap-acquisition-plan.v1", plan, "plan_id")
			recipe["recipe_id"] = objectID("tetra.release.native-bootstrap-recipe.v3", recipe, "recipe_id")
			_, err := parseRecipe(canonicalForTest(t, recipe))
			if err == nil || !strings.Contains(err.Error(), "SOURCE_ROW_IDENTITY_MISMATCH") {
				t.Fatalf("mixed V10 union arm error = %v", err)
			}
		})
	}
}

func TestResolveDNSOnceCapturesCompleteCNAMEChainAndBothAddressFamilies(t *testing.T) {
	server, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = server.Close() })
	serverErrors := make(chan error, 4)
	go func() {
		buffer := make([]byte, 4096)
		for {
			n, peer, readErr := server.ReadFrom(buffer)
			if readErr != nil {
				return
			}
			response, responseErr := dnsFixtureResponse(buffer[:n], "alias.example.invalid")
			if responseErr == nil {
				_, _ = server.WriteTo(response, peer)
			} else {
				serverErrors <- responseErr
			}
		}
	}()
	dial := func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "udp", server.LocalAddr().String())
	}
	cnames, addresses, err := resolveDNSOnce(context.Background(), "source.example.invalid", dial)
	if err != nil {
		select {
		case serverErr := <-serverErrors:
			t.Fatalf("resolver error = %v; fixture error = %v", err, serverErr)
		default:
		}
		t.Fatal(err)
	}
	if strings.Join(cnames, ",") != "alias.example.invalid" {
		t.Fatalf("CNAME chain = %v", cnames)
	}
	if strings.Join(addresses, ",") != "8.8.8.8,2001:4860:4860::8888" {
		t.Fatalf("addresses = %v", addresses)
	}
}

func TestParseCapturedDNSPreservesCNAMETraversalOrder(t *testing.T) {
	first, err := dnsFixtureResponse(dnsFixtureQuery("source.example.invalid", 1), "z-hop.example.invalid")
	if err != nil {
		t.Fatal(err)
	}
	second, err := dnsFixtureResponse(dnsFixtureQuery("z-hop.example.invalid", 1), "a-terminal.example.invalid")
	if err != nil {
		t.Fatal(err)
	}
	chain, answers, err := parseCapturedDNS("source.example.invalid", [][]byte{first, second})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(chain, ",") != "z-hop.example.invalid,a-terminal.example.invalid" {
		t.Fatalf("CNAME traversal order = %v", chain)
	}
	if strings.Join(answers, ",") != "8.8.8.8" {
		t.Fatalf("terminal answers = %v", answers)
	}
}

func TestBuildSuccessArtifactsClosesCASResponseAndReceiptIdentities(t *testing.T) {
	parsed, err := parseRecipe(canonicalForTest(t, minimalRecipe(t)))
	if err != nil {
		t.Fatal(err)
	}
	signature := cloneMap(t, parsed.sources[0].authenticationObjects[1])
	object := capturedObject{
		sourceID: parsed.sources[0].sourceID, objectID: "SL-RUST-1_97_1",
		kind: "SOURCE_ARCHIVE", relativePath: "sha256/0e/" + parsed.sources[0].expectedSHA256,
		bytes: parsed.sources[0].expectedBytes, sha256: parsed.sources[0].expectedSHA256,
	}
	observation := map[string]any{
		"ordinal": json.Number("0"), "source_id": "SL-RUST-1_97_1", "attempt": json.Number("0"),
		"dns_name": "static.rust-lang.org", "cname_count": json.Number("0"), "cnames": []any{},
		"answer_count": json.Number("1"), "answers": []any{"203.0.113.1"},
		"selected_address": "203.0.113.1", "peer_address": "203.0.113.1", "tls_version": "TLS1_3",
		"tls_peer_spki_sha256": strings.Repeat("a", 64), "http_status": json.Number("200"),
		"redirect_ordinal": json.Number("0"), "received_bytes": json.Number("242787896"),
		"received_sha256": parsed.sources[0].expectedSHA256,
	}
	observation["row_id"] = objectID("tetra.release.transport-observation-row.v1", observation, "row_id")
	artifacts, err := buildSuccessArtifacts(parsed, "HOST_I", []capturedObject{object}, []map[string]any{observation}, signature)
	if err != nil {
		t.Fatal(err)
	}
	for name, raw := range map[string][]byte{"cas": artifacts.casManifest, "responses": artifacts.responseSet, "receipt": artifacts.receipt} {
		canonical, err := canonicalJSON(raw, recipeByteLimit)
		if err != nil || !bytes.Equal(canonical, raw) {
			t.Fatalf("%s not canonical: %v", name, err)
		}
	}
	cas, _ := decodeObject(artifacts.casManifest)
	responses, _ := decodeObject(artifacts.responseSet)
	receipt, _ := decodeObject(artifacts.receipt)
	if objectID("tetra.release.source-cas.v1", cas, "cas_id") != stringValue(cas, "cas_id") {
		t.Fatal("CAS ID mismatch")
	}
	if objectID("tetra.release.http-response-set.v1", responses, "response_set_id") != stringValue(responses, "response_set_id") {
		t.Fatal("response-set ID mismatch")
	}
	if stringValue(receipt, "response_set_id") != stringValue(responses, "response_set_id") ||
		objectID("tetra.release.capture-receipt.v2", receipt, "receipt_id") != stringValue(receipt, "receipt_id") {
		t.Fatal("receipt closure mismatch")
	}
	sourceRows, _ := arrayValue(receipt, "source_rows")
	if len(sourceRows) != 1 || sourceRows[0].(map[string]any)["extraction_manifest"] != nil {
		t.Fatal("row 2 extraction must be null")
	}
	candidate, ok := mapValue(receipt, "candidate_source_lock")
	if !ok || objectID("tetra.release.native-bootstrap-source-lock.v2", candidate, "lock_id") != stringValue(candidate, "lock_id") {
		t.Fatal("candidate source lock identity mismatch")
	}
	if stringValue(sourceRows[0].(map[string]any), "verification_level") != "AUDIT_BYTES_VERIFIED" {
		t.Fatal("site receipt promoted a source row")
	}
}

func TestBuildSuccessArtifactsBindsDigestAliasedSourcesWithoutRoleLoss(t *testing.T) {
	parsed, err := parseRecipe(canonicalForTest(t, minimalRecipe(t)))
	if err != nil {
		t.Fatal(err)
	}
	alias := parsed.sources[0]
	alias.sourceID = "SL-RUST-1_97_1-MIRROR-REVIEW"
	alias.value = cloneMap(t, parsed.sources[0].value)
	alias.value["source_id"] = alias.sourceID
	alias.value["ordinal"] = json.Number("1")
	alias.value["row_id"] = objectID("tetra.release.native-bootstrap-source-row.v2", alias.value, "row_id")
	parsed.sources = append(parsed.sources, alias)
	signature := cloneMap(t, parsed.sources[0].authenticationObjects[1])
	object := capturedObject{
		sourceID: parsed.sources[0].sourceID, objectID: parsed.sources[0].sourceID,
		kind: "SOURCE_ARCHIVE", relativePath: "sha256/0e/" + parsed.sources[0].expectedSHA256,
		bytes: parsed.sources[0].expectedBytes, sha256: parsed.sources[0].expectedSHA256,
	}
	artifacts, err := buildSuccessArtifacts(parsed, "HOST_A", []capturedObject{object}, nil, signature)
	if err != nil {
		t.Fatal(err)
	}
	receipt, err := decodeObject(artifacts.receipt)
	if err != nil {
		t.Fatal(err)
	}
	rows, _ := arrayValue(receipt, "source_rows")
	if len(rows) != 2 {
		t.Fatalf("source rows = %d", len(rows))
	}
	left := rows[0].(map[string]any)["object_binding"].(map[string]any)
	right := rows[1].(map[string]any)["object_binding"].(map[string]any)
	if stringValue(left, "binding_id") != stringValue(right, "binding_id") {
		t.Fatal("digest alias produced unequal CAS bindings")
	}
}

func TestRequireSourceArchiveStageRejectsAuthenticationObjectRoleConfusion(t *testing.T) {
	payload := []byte("same bytes, wrong staged role\n")
	stage := stagedObject{capturedObject: capturedObject{
		kind: "DETACHED_SIGNATURE", bytes: uint64(len(payload)), sha256: digestBytes(payload),
	}}
	source := sourceModel{expectedSHA256: stage.sha256, expectedBytes: stage.bytes}
	if err := requireSourceArchiveStage(source, []stagedObject{stage}, map[string]int{stage.sha256: 0}); err == nil {
		t.Fatal("authentication object reused as source archive")
	}
	stage.kind = "SOURCE_ARCHIVE"
	if err := requireSourceArchiveStage(source, []stagedObject{stage}, map[string]int{stage.sha256: 0}); err != nil {
		t.Fatal(err)
	}
}

func TestNormalizeSourceAuthenticationObjectAsSourceArchive(t *testing.T) {
	source := sourceModel{expectedSHA256: strings.Repeat("a", 64)}
	stage := stagedObject{
		capturedObject: capturedObject{kind: "SOURCE_INDEX", sha256: source.expectedSHA256},
	}
	normalizeSourceArchiveStage(source, source.expectedSHA256, &stage)
	if stage.kind != "SOURCE_ARCHIVE" {
		t.Fatalf("normalized stage kind = %q", stage.kind)
	}

	other := stagedObject{capturedObject: capturedObject{kind: "SIGNED_INDEX"}}
	normalizeSourceArchiveStage(source, strings.Repeat("b", 64), &other)
	if other.kind != "SIGNED_INDEX" {
		t.Fatalf("unrelated stage kind = %q", other.kind)
	}
}

func TestVerifyDetachedOpenPGPRSAAndRejectMutation(t *testing.T) {
	data := []byte("signed source bytes\n")
	keyPacket, signaturePacket, fingerprint := pgpRSAFixture(t, data)

	directory := t.TempDir()
	dataPath, signaturePath := filepath.Join(directory, "data"), filepath.Join(directory, "signature")
	if err := os.WriteFile(dataPath, data, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(signaturePath, signaturePacket, 0o600); err != nil {
		t.Fatal(err)
	}
	dataFile, _ := os.Open(dataPath)
	signatureFile, _ := os.Open(signaturePath)
	defer dataFile.Close()
	defer signatureFile.Close()
	if err := verifyDetachedOpenPGP(dataFile, signatureFile, keyPacket, fingerprint); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dataPath, append(data, 'x'), 0o600); err != nil {
		t.Fatal(err)
	}
	mutated, _ := os.Open(dataPath)
	defer mutated.Close()
	if err := verifyDetachedOpenPGP(mutated, signatureFile, keyPacket, fingerprint); err == nil {
		t.Fatal("mutated signed data accepted")
	}
	if err := os.WriteFile(dataPath, data, 0o600); err != nil {
		t.Fatal(err)
	}
	bareKey, bareSignature, bareFingerprint := barePGPRSAFixture(t, data)
	bareSignaturePath := filepath.Join(directory, "bare-signature")
	if err := os.WriteFile(bareSignaturePath, bareSignature, 0o600); err != nil {
		t.Fatal(err)
	}
	bareSignatureFile, err := os.Open(bareSignaturePath)
	if err != nil {
		t.Fatal(err)
	}
	defer bareSignatureFile.Close()
	if err := verifyDetachedOpenPGP(dataFile, bareSignatureFile, bareKey, bareFingerprint); err == nil {
		t.Fatal("bare signing key without self-certification accepted")
	}
}

func TestVerifyDetachedOpenPGPIgnoresUnrelatedMalformedSubkeyBinding(t *testing.T) {
	data := []byte("signed by the required authority\n")
	unrelatedKeyring, _, _ := pgpRSAFixture(t, []byte("unrelated authority\n"))
	targetKeyring, signature, targetFingerprint := pgpRSAFixture(t, data)

	corruptedUnrelated := append([]byte(nil), unrelatedKeyring...)
	corruptedUnrelated[len(corruptedUnrelated)-1] ^= 1
	combinedKeyring := append(corruptedUnrelated, targetKeyring...)
	if err := verifyDetachedOpenPGPBytes(
		data, signature, combinedKeyring, targetFingerprint,
	); err != nil {
		t.Fatalf("required authority rejected because an unrelated binding is malformed: %v", err)
	}

	corruptedTarget := append([]byte(nil), targetKeyring...)
	corruptedTarget[len(corruptedTarget)-1] ^= 1
	if err := verifyDetachedOpenPGPBytes(
		data, signature, corruptedTarget, targetFingerprint,
	); err == nil {
		t.Fatal("required authority with malformed subkey binding accepted")
	}
}

func TestVerifyDetachedOpenPGPPrimaryAuthorityAcceptsBoundSigningSubkey(t *testing.T) {
	data := []byte("signed by an authorized signing subkey\n")
	keyring, signature, primaryFingerprint, subkeyFingerprint := pgpRSASigningSubkeyFixture(t, data)
	if primaryFingerprint == subkeyFingerprint {
		t.Fatal("fixture primary and signing subkey fingerprints are equal")
	}
	if err := verifyDetachedOpenPGPBytes(data, signature, keyring, primaryFingerprint); err != nil {
		t.Fatalf("primary authority rejected its bound signing subkey: %v", err)
	}
	if err := verifyDetachedOpenPGPBytes(data, signature, keyring, subkeyFingerprint); err != nil {
		t.Fatalf("exact signing subkey authority rejected valid signature: %v", err)
	}
}

func TestVerifyDetachedOpenPGPCertifyOnlyPrimaryAcceptsBoundSigningSubkey(t *testing.T) {
	data := []byte("signed by a subkey bound to a certify-only primary\n")
	keyring, signature, primaryFingerprint, _ := pgpRSASigningSubkeyFixtureWithPrimarySigning(
		t, data, false,
	)
	if err := verifyDetachedOpenPGPBytes(data, signature, keyring, primaryFingerprint); err != nil {
		t.Fatalf("certify-only primary authority rejected its bound signing subkey: %v", err)
	}
}

func TestVerifyDetachedOpenPGPPostExpirySubkeyRequiresExplicitPolicy(t *testing.T) {
	data := []byte("signed after the frozen subkey expiration\n")
	keyring, signature, primaryFingerprint, _ := pgpRSASigningSubkeyFixtureAt(
		t, data, 1, 2*time.Second,
	)
	if err := verifyDetachedOpenPGPBytes(data, signature, keyring, primaryFingerprint); err == nil ||
		!strings.Contains(err.Error(), "invalid at signing time") {
		t.Fatalf("generic expired signing-subkey verification error = %v", err)
	}
	err := verifyDetachedOpenPGPReader(
		func() (io.Reader, error) { return bytes.NewReader(data), nil },
		int64(len(data)), signature, keyring, primaryFingerprint,
		func(pgpSignature) openPGPAuthorityPolicy {
			return openPGPAuthorityPolicy{
				validateAuthority: true, allowPrimaryKeyExpiry: true,
				allowSigningSubkeyExpiry: true,
			}
		},
	)
	if err != nil {
		t.Fatalf("explicit post-expiry signing-subkey policy rejected valid signature: %v", err)
	}
}

func TestVerifyDetachedOpenPGPReaderRejectsSHA1UnlessExplicit(t *testing.T) {
	data := []byte("legacy SHA-1 signed source bytes\n")
	keyring, signature, fingerprint := pgpRSAFixtureWithHash(t, data, crypto.SHA1)
	if err := verifyDetachedOpenPGPBytes(data, signature, keyring, fingerprint); err == nil ||
		!strings.Contains(err.Error(), "OpenPGP SHA-1 signature forbidden") {
		t.Fatalf("generic SHA-1 verification error = %v", err)
	}
	err := verifyDetachedOpenPGPReader(
		func() (io.Reader, error) { return bytes.NewReader(data), nil },
		int64(len(data)), signature, keyring, fingerprint,
		func(pgpSignature) openPGPAuthorityPolicy {
			return openPGPAuthorityPolicy{validateAuthority: true, allowSHA1: true}
		},
	)
	if err != nil {
		t.Fatalf("explicit SHA-1 policy rejected valid signature: %v", err)
	}
}

func TestOpenPGPSizeFailureReportsSourceAndCounts(t *testing.T) {
	data := []byte("diagnostic signed payload\n")
	keyring, signature, fingerprint := pgpRSAFixture(t, data)
	openStage := func(name, kind string, raw []byte) stagedObject {
		t.Helper()
		path := filepath.Join(t.TempDir(), name)
		if err := os.WriteFile(path, raw, 0o600); err != nil {
			t.Fatal(err)
		}
		file, err := os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		return stagedObject{
			capturedObject: capturedObject{
				kind: kind, bytes: uint64(len(raw)), sha256: digestBytes(raw),
			},
			file: file,
		}
	}
	staged := []stagedObject{
		openStage("data", "SOURCE_ARCHIVE", data),
		openStage("signature", "SIGNATURE", signature),
		openStage("keyring", "KEY", keyring),
	}
	defer closeStages(staged)
	byDigest := make(map[string]int, len(staged))
	for index := range staged {
		byDigest[staged[index].sha256] = index
	}
	source := sourceModel{
		sourceID: "SL-DIAGNOSTIC", expectedBytes: uint64(len(data) + 1),
		expectedSHA256: digestBytes(data), authenticationMode: "OPENPGP_DETACHED_V1",
		authenticationObjects: []map[string]any{
			{"kind": "SOURCE_ARCHIVE", "sha256": digestBytes(data)},
			{
				"kind": "SIGNATURE", "sha256": digestBytes(signature),
				"signer_fingerprint": fingerprint,
			},
			{"kind": "KEY", "sha256": digestBytes(keyring)},
		},
	}
	err := verifyOpenPGPProfile(source, staged, byDigest)
	want := fmt.Sprintf(
		"source_id=SL-DIAGNOSTIC: OpenPGP signed payload size mismatch: "+
			"consumed=%d expected=%d",
		len(data), len(data)+1,
	)
	if err == nil || err.Error() != want {
		t.Fatalf("OpenPGP size diagnostic = %v, want %q", err, want)
	}
}

func TestSignedChannelManifestUsesManifestByteAuthority(t *testing.T) {
	source := sourceModel{
		sourceID:           "SL-RUST-1_90_0",
		expectedBytes:      272348992,
		authenticationMode: "OPENPGP_SIGNED_CHANNEL_MANIFEST_PLUS_SOURCE_SHA256_V1",
	}
	manifest := map[string]any{
		"kind":  "MANIFEST",
		"bytes": json.Number("948974"),
	}
	got, err := openPGPSignedPayloadBytes(source, manifest)
	if err != nil {
		t.Fatal(err)
	}
	if got != 948974 {
		t.Fatalf("signed manifest bytes = %d, want 948974", got)
	}
	if _, err := openPGPSignedPayloadBytes(source, map[string]any{"kind": "MANIFEST"}); err == nil {
		t.Fatal("missing signed manifest byte authority was accepted")
	}
	archiveBytes, err := openPGPSignedPayloadBytes(source, map[string]any{"kind": "SOURCE"})
	if err != nil {
		t.Fatal(err)
	}
	if archiveBytes != int64(source.expectedBytes) {
		t.Fatalf("source archive bytes = %d, want %d", archiveBytes, source.expectedBytes)
	}
}

func TestLegacyGCCSHA1PolicyIsExact(t *testing.T) {
	source := sourceModel{
		sourceID: "SL-GCC-16_1", expectedBytes: 102456900,
		expectedSHA256:     "50efb4d94c3397aff3b0d61a5abd748b4dd31d9d3f2ab7be05b171d36a510f79",
		authenticationMode: "OPENPGP_DETACHED_EXACT_SHA1_LEGACY_V1",
	}
	signature := map[string]any{
		"bytes":              json.Number("543"),
		"sha256":             "33a851c045ea2ef6f580d82b2abfb1dc75d8b270727800028ca5f40c3b4a4246",
		"signer_fingerprint": "D3A93CAD751C2AF4F8C7AD516C35B99309B5FA62",
	}
	parsed := pgpSignature{
		typeID: 0, publicAlgorithm: 1, hashAlgorithm: 2,
		issuerKeyID:  "6C35B99309B5FA62",
		creationTime: time.Unix(1777541050, 0).UTC(),
	}
	if !allowLegacyGCCSHA1Signature(source, signature, parsed) {
		t.Fatal("exact frozen GCC legacy signature policy rejected")
	}

	tests := []struct {
		name   string
		mutate func(*sourceModel, map[string]any, *pgpSignature)
	}{
		{"source", func(value *sourceModel, _ map[string]any, _ *pgpSignature) {
			value.sourceID = "SL-GCC-16_2"
		}},
		{"archive bytes", func(value *sourceModel, _ map[string]any, _ *pgpSignature) {
			value.expectedBytes++
		}},
		{"archive digest", func(value *sourceModel, _ map[string]any, _ *pgpSignature) {
			value.expectedSHA256 = strings.Repeat("0", 64)
		}},
		{"mode", func(value *sourceModel, _ map[string]any, _ *pgpSignature) {
			value.authenticationMode = "OPENPGP_DETACHED_V1"
		}},
		{"signature bytes", func(_ *sourceModel, value map[string]any, _ *pgpSignature) {
			value["bytes"] = json.Number("542")
		}},
		{"signature digest", func(_ *sourceModel, value map[string]any, _ *pgpSignature) {
			value["sha256"] = strings.Repeat("0", 64)
		}},
		{"signer", func(_ *sourceModel, value map[string]any, _ *pgpSignature) {
			value["signer_fingerprint"] = strings.Repeat("0", 40)
		}},
		{"signature type", func(_ *sourceModel, _ map[string]any, value *pgpSignature) {
			value.typeID = 1
		}},
		{"public algorithm", func(_ *sourceModel, _ map[string]any, value *pgpSignature) {
			value.publicAlgorithm = 3
		}},
		{"hash algorithm", func(_ *sourceModel, _ map[string]any, value *pgpSignature) {
			value.hashAlgorithm = 8
		}},
		{"creation time", func(_ *sourceModel, _ map[string]any, value *pgpSignature) {
			value.creationTime = value.creationTime.Add(time.Second)
		}},
		{"issuer key", func(_ *sourceModel, _ map[string]any, value *pgpSignature) {
			value.issuerKeyID = strings.Repeat("0", 16)
		}},
		{"issuer fingerprint", func(_ *sourceModel, _ map[string]any, value *pgpSignature) {
			value.issuerFingerprint = strings.Repeat("0", 40)
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			mutatedSource := source
			mutatedSignature := cloneMap(t, signature)
			mutatedParsed := parsed
			test.mutate(&mutatedSource, mutatedSignature, &mutatedParsed)
			if allowLegacyGCCSHA1Signature(mutatedSource, mutatedSignature, mutatedParsed) {
				t.Fatal("mutated GCC legacy signature policy accepted")
			}
		})
	}
}

func TestGNULegacyPostExpiryPrimaryPolicyIsExact(t *testing.T) {
	tests := []struct {
		name      string
		source    sourceModel
		signature map[string]any
		parsed    pgpSignature
	}{
		{
			name: "GMP 6.3",
			source: sourceModel{
				sourceID: "SL-GMP-6_3", expectedBytes: 2094196,
				expectedSHA256:     "a3c2b80201b89e68616f4ad30bc66aee4927c3ce50e33929ca819d5c43538898",
				authenticationMode: "OPENPGP_DETACHED_EXACT_POST_EXPIRY_PRIMARY_V1",
			},
			signature: map[string]any{
				"bytes":              json.Number("374"),
				"sha256":             "94def8c1a731854de684689126046ec93589147abd4cd0025f12d741d323aa82",
				"signer_fingerprint": "343C2FF0FBEE5EC2EDBEF399F3599FF828C67298",
			},
			parsed: pgpSignature{
				typeID: 0, publicAlgorithm: 1, hashAlgorithm: 10,
				issuerKeyID:       "F3599FF828C67298",
				issuerFingerprint: "343C2FF0FBEE5EC2EDBEF399F3599FF828C67298",
				creationTime:      time.Unix(1690719513, 0).UTC(),
			},
		},
		{
			name: "MPC 1.3.1",
			source: sourceModel{
				sourceID: "SL-MPC-1_3_1", expectedBytes: 773573,
				expectedSHA256:     "ab642492f5cf882b74aa0cb730cd410a81edcdbec895183ce930e706c1c759b8",
				authenticationMode: "OPENPGP_DETACHED_EXACT_POST_EXPIRY_PRIMARY_V1",
			},
			signature: map[string]any{
				"bytes":              json.Number("119"),
				"sha256":             "1e34f97870c82ba4ba3e96e3f134906e3d1a43b88ed52061bf1b44f3b6ed1991",
				"signer_fingerprint": "AD17A21EF8AED8F1CC02DBD9F7D5C9BF765C61E3",
			},
			parsed: pgpSignature{
				typeID: 0, publicAlgorithm: 17, hashAlgorithm: 8,
				issuerKeyID:       "F7D5C9BF765C61E3",
				issuerFingerprint: "AD17A21EF8AED8F1CC02DBD9F7D5C9BF765C61E3",
				creationTime:      time.Unix(1671098382, 0).UTC(),
			},
		},
	}
	mutations := []struct {
		name   string
		mutate func(*sourceModel, map[string]any, *pgpSignature)
	}{
		{"source", func(value *sourceModel, _ map[string]any, _ *pgpSignature) {
			value.sourceID += "-mutated"
		}},
		{"archive bytes", func(value *sourceModel, _ map[string]any, _ *pgpSignature) {
			value.expectedBytes++
		}},
		{"archive digest", func(value *sourceModel, _ map[string]any, _ *pgpSignature) {
			value.expectedSHA256 = strings.Repeat("0", 64)
		}},
		{"mode", func(value *sourceModel, _ map[string]any, _ *pgpSignature) {
			value.authenticationMode = "OPENPGP_DETACHED_V1"
		}},
		{"signature bytes", func(_ *sourceModel, value map[string]any, _ *pgpSignature) {
			value["bytes"] = json.Number("0")
		}},
		{"signature digest", func(_ *sourceModel, value map[string]any, _ *pgpSignature) {
			value["sha256"] = strings.Repeat("0", 64)
		}},
		{"signer", func(_ *sourceModel, value map[string]any, _ *pgpSignature) {
			value["signer_fingerprint"] = strings.Repeat("0", 40)
		}},
		{"signature type", func(_ *sourceModel, _ map[string]any, value *pgpSignature) {
			value.typeID++
		}},
		{"public algorithm", func(_ *sourceModel, _ map[string]any, value *pgpSignature) {
			value.publicAlgorithm++
		}},
		{"hash algorithm", func(_ *sourceModel, _ map[string]any, value *pgpSignature) {
			value.hashAlgorithm++
		}},
		{"creation time", func(_ *sourceModel, _ map[string]any, value *pgpSignature) {
			value.creationTime = value.creationTime.Add(time.Second)
		}},
		{"issuer fingerprint", func(_ *sourceModel, _ map[string]any, value *pgpSignature) {
			value.issuerFingerprint = strings.Repeat("0", 40)
		}},
		{"issuer key ID", func(_ *sourceModel, _ map[string]any, value *pgpSignature) {
			value.issuerKeyID = strings.Repeat("0", 16)
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if !allowExactGNULegacyPostExpiryPrimary(test.source, test.signature, test.parsed) {
				t.Fatal("exact frozen GNU post-expiry primary policy rejected")
			}
			for _, mutation := range mutations {
				t.Run(mutation.name, func(t *testing.T) {
					source := test.source
					signature := cloneMap(t, test.signature)
					parsed := test.parsed
					mutation.mutate(&source, signature, &parsed)
					if allowExactGNULegacyPostExpiryPrimary(source, signature, parsed) {
						t.Fatal("mutated GNU post-expiry primary policy accepted")
					}
				})
			}
		})
	}
}

func TestBinutilsPostExpirySubkeyPolicyIsExact(t *testing.T) {
	source := sourceModel{
		sourceID: "SL-BINUTILS-2_46_1", expectedBytes: 28636456,
		expectedSHA256:     "e127a709cba24c76de8936cb7083dd768f28cd37eb010492e2f19b71eb1294e4",
		authenticationMode: "OPENPGP_DETACHED_EXACT_POST_EXPIRY_SUBKEY_V1",
	}
	signature := map[string]any{
		"bytes":              json.Number("395"),
		"sha256":             "43d12006876d390ea1644cfecfad56fc71871b884dcc4826a0af1a101f677d30",
		"signer_fingerprint": "5EF3A41171BB77E6110ED2D01F3D03348DB1A3E2",
	}
	parsed := pgpSignature{
		typeID: 0, publicAlgorithm: 22, hashAlgorithm: 10,
		issuerKeyID:       "738409F520DF9190",
		issuerFingerprint: "25A6BB88DD9B764C6B5541C2738409F520DF9190",
		creationTime:      time.Unix(1780958567, 0).UTC(),
	}
	if !allowExactBinutilsPostExpirySubkey(source, signature, parsed) {
		t.Fatal("exact frozen Binutils post-expiry signing-subkey policy rejected")
	}

	tests := []struct {
		name   string
		mutate func(*sourceModel, map[string]any, *pgpSignature)
	}{
		{"source", func(value *sourceModel, _ map[string]any, _ *pgpSignature) {
			value.sourceID = "SL-BINUTILS-2_46_2"
		}},
		{"archive bytes", func(value *sourceModel, _ map[string]any, _ *pgpSignature) {
			value.expectedBytes++
		}},
		{"archive digest", func(value *sourceModel, _ map[string]any, _ *pgpSignature) {
			value.expectedSHA256 = strings.Repeat("0", 64)
		}},
		{"mode", func(value *sourceModel, _ map[string]any, _ *pgpSignature) {
			value.authenticationMode = "OPENPGP_DETACHED_V1"
		}},
		{"signature digest", func(_ *sourceModel, value map[string]any, _ *pgpSignature) {
			value["sha256"] = strings.Repeat("0", 64)
		}},
		{"signature bytes", func(_ *sourceModel, value map[string]any, _ *pgpSignature) {
			value["bytes"] = json.Number("396")
		}},
		{"primary signer", func(_ *sourceModel, value map[string]any, _ *pgpSignature) {
			value["signer_fingerprint"] = strings.Repeat("0", 40)
		}},
		{"issuer fingerprint", func(_ *sourceModel, _ map[string]any, value *pgpSignature) {
			value.issuerFingerprint = strings.Repeat("0", 40)
		}},
		{"issuer key ID", func(_ *sourceModel, _ map[string]any, value *pgpSignature) {
			value.issuerKeyID = strings.Repeat("0", 16)
		}},
		{"signature type", func(_ *sourceModel, _ map[string]any, value *pgpSignature) {
			value.typeID++
		}},
		{"public algorithm", func(_ *sourceModel, _ map[string]any, value *pgpSignature) {
			value.publicAlgorithm++
		}},
		{"hash algorithm", func(_ *sourceModel, _ map[string]any, value *pgpSignature) {
			value.hashAlgorithm++
		}},
		{"creation time", func(_ *sourceModel, _ map[string]any, value *pgpSignature) {
			value.creationTime = value.creationTime.Add(time.Second)
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			mutatedSource := source
			mutatedSignature := cloneMap(t, signature)
			mutatedParsed := parsed
			test.mutate(&mutatedSource, mutatedSignature, &mutatedParsed)
			if allowExactBinutilsPostExpirySubkey(mutatedSource, mutatedSignature, mutatedParsed) {
				t.Fatal("mutated Binutils post-expiry signing-subkey policy accepted")
			}
		})
	}
}

func TestVerifyOpenPGPProfileRejectsMultiplePinnedKeys(t *testing.T) {
	data := []byte("threshold signed source\n")
	keyOne, signatureOne, fingerprintOne := pgpRSAFixture(t, data)
	keyTwo, signatureTwo, fingerprintTwo := pgpRSAFixture(t, data)
	directory := t.TempDir()
	root, err := os.Open(directory)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	dataStage, _ := stageBytes(int(root.Fd()), data, "SL-DEBIAN", "SOURCE", "SOURCE_ARCHIVE")
	signatureOneStage, _ := stageBytes(int(root.Fd()), signatureOne, "SL-DEBIAN", "SIG-1", "DETACHED_SIGNATURE")
	signatureTwoStage, _ := stageBytes(int(root.Fd()), signatureTwo, "SL-DEBIAN", "SIG-2", "DETACHED_SIGNATURE")
	keyOneStage, _ := stageBytes(int(root.Fd()), keyOne, "SL-DEBIAN", "KEY-1", "KEYRING")
	keyTwoStage, _ := stageBytes(int(root.Fd()), keyTwo, "SL-DEBIAN", "KEY-2", "KEYRING")
	defer closeStages([]stagedObject{dataStage, signatureOneStage, signatureTwoStage, keyOneStage, keyTwoStage})
	objects := []map[string]any{
		{"kind": "SOURCE_ARCHIVE", "sha256": dataStage.sha256},
		{"kind": "DETACHED_SIGNATURE", "sha256": signatureOneStage.sha256, "signer_fingerprint": fingerprintOne},
		{"kind": "DETACHED_SIGNATURE", "sha256": signatureTwoStage.sha256, "signer_fingerprint": fingerprintTwo},
		{"kind": "KEYRING", "sha256": keyOneStage.sha256},
		{"kind": "KEYRING", "sha256": keyTwoStage.sha256},
	}
	source := sourceModel{
		expectedSHA256: dataStage.sha256, authenticationMode: "OPENPGP_THRESHOLD_2",
		authenticationObjects: objects, value: map[string]any{"filename": "source.tar"},
	}
	stages := []stagedObject{dataStage, signatureOneStage, signatureTwoStage, keyOneStage, keyTwoStage}
	byDigest := map[string]int{dataStage.sha256: 0, signatureOneStage.sha256: 1, signatureTwoStage.sha256: 2, keyOneStage.sha256: 3, keyTwoStage.sha256: 4}
	if err := verifyOpenPGPProfile(source, stages, byDigest); err == nil {
		t.Fatal("V15 accepted ambiguous non-Debian key authority")
	}
}

func TestV14TLSBoundsAreHostExact(t *testing.T) {
	minimum, maximum := tlsVersionBounds("cdn.kernel.org")
	if minimum != tls.VersionTLS12 || maximum != tls.VersionTLS13 {
		t.Fatalf("kernel TLS bounds = %#x..%#x", minimum, maximum)
	}
	for _, host := range []string{"kernel.org", "www.kernel.org", "example.invalid"} {
		minimum, maximum = tlsVersionBounds(host)
		if minimum != tls.VersionTLS13 || maximum != tls.VersionTLS13 {
			t.Fatalf("%s TLS bounds = %#x..%#x", host, minimum, maximum)
		}
	}
}

func TestV14GitHubReleaseAssetQueryPolicyIsTupleExact(t *testing.T) {
	requestURL, err := url.Parse("https://github.com/Kitware/CMake/releases/download/v4.3.4/cmake-4.3.4.tar.gz")
	if err != nil {
		t.Fatal(err)
	}
	destination, err := url.Parse("https://release-assets.githubusercontent.com/github-production-release-asset/537699/24e5649f-3e31-4ebf-acd5-0fc89cedfe78?sp=r&sig=ephemeral")
	if err != nil {
		t.Fatal(err)
	}
	expected := map[string]any{
		"status": json.Number("302"), "source_host": "github.com",
		"destination_host": "release-assets.githubusercontent.com",
		"destination_path": "/github-production-release-asset/537699/24e5649f-3e31-4ebf-acd5-0fc89cedfe78",
	}
	if err := validateRedirectIdentity("SL-CMAKE-4_3_4", requestURL, destination, http.StatusFound, expected); err != nil {
		t.Fatalf("exact release-asset redirect rejected: %v", err)
	}

	mutations := []struct {
		name     string
		sourceID string
		location string
		status   int
	}{
		{"source", "SL-CMAKE-4_3_5", destination.String(), http.StatusFound},
		{"host", "SL-CMAKE-4_3_4", "https://objects.githubusercontent.com" + destination.EscapedPath() + "?sig=x", http.StatusFound},
		{"path", "SL-CMAKE-4_3_4", "https://release-assets.githubusercontent.com/github-production-release-asset/537699/changed?sig=x", http.StatusFound},
		{"status", "SL-CMAKE-4_3_4", destination.String(), http.StatusTemporaryRedirect},
	}
	for _, mutation := range mutations {
		t.Run(mutation.name, func(t *testing.T) {
			location, parseErr := url.Parse(mutation.location)
			if parseErr != nil {
				t.Fatal(parseErr)
			}
			if err := validateRedirectIdentity(mutation.sourceID, requestURL, location, mutation.status, expected); err == nil {
				t.Fatal("mutated query-bearing redirect accepted")
			}
		})
	}

	stable, err := url.Parse("https://codeload.github.com/ninja-build/ninja/tar.gz/refs/tags/v1.13.2?sig=forbidden")
	if err != nil {
		t.Fatal(err)
	}
	stableExpected := map[string]any{
		"status": json.Number("302"), "source_host": "github.com", "destination_host": "codeload.github.com",
		"destination_path": "/ninja-build/ninja/tar.gz/refs/tags/v1.13.2",
	}
	if err := validateRedirectIdentity("SL-NINJA-1_13_2", requestURL, stable, http.StatusFound, stableExpected); err == nil {
		t.Fatal("query on non-release-asset redirect accepted")
	}
}

func TestV35GoDownloadRedirectPolicyIsTupleExact(t *testing.T) {
	requestURL, err := url.Parse("https://go.dev/dl/go1.17.13.src.tar.gz")
	if err != nil {
		t.Fatal(err)
	}
	destination, err := url.Parse("https://dl.google.com/go/go1.17.13.src.tar.gz")
	if err != nil {
		t.Fatal(err)
	}
	expected := map[string]any{
		"status": json.Number("302"), "source_host": "go.dev",
		"destination_host": "dl.google.com",
		"destination_path": "/go/go1.17.13.src.tar.gz",
	}
	if err := validateRedirectIdentity(
		"SL-GO-1_17_13", requestURL, destination, http.StatusFound, expected,
	); err != nil {
		t.Fatalf("exact Go download redirect rejected: %v", err)
	}
	mutations := []struct {
		name, location string
		status         int
	}{
		{"status", destination.String(), http.StatusTemporaryRedirect},
		{"host", "https://storage.googleapis.com/go/go1.17.13.src.tar.gz", http.StatusFound},
		{"path", "https://dl.google.com/go/go1.17.14.src.tar.gz", http.StatusFound},
		{"query", destination.String() + "?download=1", http.StatusFound},
	}
	for _, mutation := range mutations {
		t.Run(mutation.name, func(t *testing.T) {
			location, parseErr := url.Parse(mutation.location)
			if parseErr != nil {
				t.Fatal(parseErr)
			}
			if err := validateRedirectIdentity(
				"SL-GO-1_17_13", requestURL, location, mutation.status, expected,
			); err == nil {
				t.Fatal("mutated Go download redirect accepted")
			}
		})
	}
}

func TestV14QEMUPostExpiryExceptionIsTupleExact(t *testing.T) {
	source := sourceModel{
		sourceID: "SL-QEMU-11_0_2", expectedSHA256: "3745f6ea88e2e87fe0dc838b2b1d4e0a770bf48e01a1d5a186842a1fff76ccf5",
		authenticationMode: "OPENPGP_DETACHED_EXACT_POST_EXPIRY_V1",
	}
	signature := map[string]any{
		"sha256":             "90930d077385f63676da944f9e849767eca75a25657425d7bdae968af7aaf811",
		"signer_fingerprint": "CEACC9E15534EBABB82D3FA03353C9CEF108B584",
	}
	if !allowQEMUPostExpiry(source, signature, time.Unix(1782519246, 0).UTC()) {
		t.Fatal("exact QEMU expiry exception rejected")
	}
	for _, mutation := range []func(*sourceModel, map[string]any, *time.Time){
		func(value *sourceModel, _ map[string]any, _ *time.Time) { value.sourceID = "SL-QEMU-11_0_3" },
		func(value *sourceModel, _ map[string]any, _ *time.Time) {
			value.expectedSHA256 = strings.Repeat("0", 64)
		},
		func(_ *sourceModel, value map[string]any, _ *time.Time) { value["sha256"] = strings.Repeat("0", 64) },
		func(_ *sourceModel, value map[string]any, _ *time.Time) {
			value["signer_fingerprint"] = strings.Repeat("0", 40)
		},
		func(_ *sourceModel, _ map[string]any, value *time.Time) { *value = value.Add(time.Second) },
	} {
		candidateSource := source
		candidateSignature := map[string]any{"sha256": signature["sha256"], "signer_fingerprint": signature["signer_fingerprint"]}
		created := time.Unix(1782519246, 0).UTC()
		mutation(&candidateSource, candidateSignature, &created)
		if allowQEMUPostExpiry(candidateSource, candidateSignature, created) {
			t.Fatal("mutated QEMU expiry exception accepted")
		}
	}
}

func TestStageReaderSizeMismatchReportsOnlySanitizedIdentityCountsAndDigest(t *testing.T) {
	rootFile, err := os.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer rootFile.Close()
	_, err = stageReader(
		int(rootFile.Fd()), strings.NewReader("abc"),
		"SL-PUBLIC-TEST", "AUTH-PUBLIC-TEST", "SOURCE_ARCHIVE",
		4, strings.Repeat("0", 64),
	)
	if err == nil {
		t.Fatal("short source body passed exact-size validation")
	}
	expected := "source artifact size mismatch: source_id=SL-PUBLIC-TEST object_id=AUTH-PUBLIC-TEST expected_bytes=4 received_bytes=3 received_sha256=ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"
	if err.Error() != expected {
		t.Fatalf("size diagnostic = %q", err)
	}
	for _, forbidden := range []string{"http://", "https://", "?", "abc"} {
		if strings.Contains(err.Error(), forbidden) {
			t.Fatalf("size diagnostic leaked %q", forbidden)
		}
	}
}

func TestStageReaderBoundedCapturesCompleteDynamicProvenanceBytes(t *testing.T) {
	rootFile, err := os.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer rootFile.Close()
	payload := []byte("complete dynamic provenance\n")
	stage, err := stageReaderBounded(
		int(rootFile.Fd()), bytes.NewReader(payload),
		"SL-MARKUPSAFE-3_0_3", "AUTH-MARKUPSAFE-3_0_3-PROVENANCE",
		"PEP_740_PROVENANCE_DYNAMIC_INCLUSION_PROOF", uint64(len(payload)+8),
	)
	if err != nil {
		t.Fatal(err)
	}
	defer stage.file.Close()
	if stage.bytes != uint64(len(payload)) || stage.sha256 != digestBytes(payload) {
		t.Fatalf("bounded stage = bytes:%d sha256:%s", stage.bytes, stage.sha256)
	}
	if _, err := stageReaderBounded(
		int(rootFile.Fd()), strings.NewReader("too long"),
		"SL-MARKUPSAFE-3_0_3", "AUTH-MARKUPSAFE-3_0_3-PROVENANCE",
		"PEP_740_PROVENANCE_DYNAMIC_INCLUSION_PROOF", 7,
	); err == nil || err.Error() != "source artifact exceeds bounded size: source_id=SL-MARKUPSAFE-3_0_3 object_id=AUTH-MARKUPSAFE-3_0_3-PROVENANCE maximum_bytes=7" {
		t.Fatalf("bounded oversize error = %v", err)
	}
}

func TestPEP740StableCoreExcludesOnlyDynamicInclusionProof(t *testing.T) {
	raw, err := os.ReadFile("testdata/markupsafe-3.0.3.provenance.json")
	if err != nil {
		t.Fatal(err)
	}
	digest, err := pep740StableCoreSHA256(raw)
	if err != nil {
		t.Fatal(err)
	}
	const expected = "9a5673890f36887ec0f26e7d3875fcdd7f53e96519ab1f0f9556cd7d3f8e911b"
	if digest != expected {
		t.Fatalf("stable core = %s", digest)
	}
	var document map[string]any
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if err := decoder.Decode(&document); err != nil {
		t.Fatal(err)
	}
	entry := document["attestation_bundles"].([]any)[0].(map[string]any)["attestations"].([]any)[0].(map[string]any)["verification_material"].(map[string]any)["transparency_entries"].([]any)[0].(map[string]any)
	entry["inclusionProof"] = map[string]any{
		"checkpoint": map[string]any{"envelope": "new cryptographically verified checkpoint"},
		"hashes":     []any{}, "logIndex": "1", "rootHash": strings.Repeat("A", 44), "treeSize": "2",
	}
	mutatedProof, err := canonicalValue(document)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := pep740StableCoreSHA256(mutatedProof); err != nil || got != expected {
		t.Fatalf("dynamic proof changed stable core: digest=%s err=%v", got, err)
	}
	document["attestation_bundles"].([]any)[0].(map[string]any)["publisher"].(map[string]any)["repository"] = "attacker/repository"
	mutatedPublisher, err := canonicalValue(document)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := pep740StableCoreSHA256(mutatedPublisher); err != nil || got == expected {
		t.Fatalf("publisher mutation retained stable core: digest=%s err=%v", got, err)
	}
}

func TestPackagingPEP740StableCoreAndDownloadTupleAreExact(t *testing.T) {
	raw, err := os.ReadFile("testdata/packaging-26.2.provenance.json")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := pep740StableCoreSHA256(raw); err != nil || got != packagingPEP740CoreSHA {
		t.Fatalf("packaging stable core = %s, %v", got, err)
	}
	if !isDynamicPEP740DownloadTuple(
		"SL-PACKAGING-26_2", "AUTH-PACKAGING-26_2-PROVENANCE",
		"PEP_740_PROVENANCE_DYNAMIC_INCLUSION_PROOF", "https://pypi.org",
		"/integrity/packaging/26.2/packaging-26.2.tar.gz/provenance",
		packagingPEP740CoreSHA, dynamicPEP740MaxBytes,
	) {
		t.Fatal("exact packaging dynamic provenance tuple rejected")
	}
	if isDynamicPEP740DownloadTuple(
		"SL-PACKAGING-26_2", "AUTH-PACKAGING-26_2-PROVENANCE",
		"PEP_740_PROVENANCE_DYNAMIC_INCLUSION_PROOF", "https://pypi.org",
		"/integrity/packaging/26.2/packaging-26.2.tar.gz/provenance",
		markupSafePEP740CoreSHA, dynamicPEP740MaxBytes,
	) {
		t.Fatal("packaging tuple accepted the MarkupSafe stable core")
	}
}

func TestDescriptorRelativeCASInstallIsNoReplaceAndRollbackSafe(t *testing.T) {
	root := t.TempDir()
	rootFile, err := os.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer rootFile.Close()
	payload := []byte("captured source\n")
	stage, err := stageBytes(int(rootFile.Fd()), payload, "SL-TEST-1", "AUTH-TEST", "SOURCE_ARCHIVE")
	if err != nil {
		t.Fatal(err)
	}
	defer stage.file.Close()
	installed, err := installCASObjects(int(rootFile.Fd()), []stagedObject{stage})
	if err != nil {
		t.Fatal(err)
	}
	if installed[0] != stage.relativePath {
		t.Fatalf("installed = %v", installed)
	}
	got, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(stage.relativePath)))
	if err != nil || !bytes.Equal(got, payload) {
		t.Fatalf("CAS payload = %q, %v", got, err)
	}
	if _, err := installCASObjects(int(rootFile.Fd()), []stagedObject{stage}); err == nil {
		t.Fatal("same-generation CAS replacement accepted")
	}
	rollbackCASObjects(int(rootFile.Fd()), installed)
	if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(stage.relativePath))); !os.IsNotExist(err) {
		t.Fatalf("CAS rollback left object: %v", err)
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("CAS rollback left named residue: %v", entries)
	}
	failedStage, err := stageBytes(int(rootFile.Fd()), payload, "SL-TEST-1", "AUTH-FAIL", "SOURCE_ARCHIVE")
	if err != nil {
		t.Fatal(err)
	}
	_ = failedStage.file.Close()
	if _, err := installCASObjects(int(rootFile.Fd()), []stagedObject{failedStage}); err == nil {
		t.Fatal("closed anonymous stage unexpectedly installed")
	}
	entries, err = os.ReadDir(root)
	if err != nil || len(entries) != 0 {
		t.Fatalf("failed CAS install left named residue: %v, %v", entries, err)
	}
}

func TestRequireEmptyOutputFDRejectsReadWriteDescriptor(t *testing.T) {
	path := filepath.Join(t.TempDir(), "output")
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if err := requireEmptyOutputFD(int(file.Fd())); err == nil {
		t.Fatal("read-write output descriptor accepted")
	}
}

func TestCaptureFailureClassificationPreservesV10AttestationAndPublicationClasses(t *testing.T) {
	attestation := classifyCaptureError(sourceModel{
		sourceID: "SL-PYTHON-3_14_6", authenticationMode: "SIGSTORE_BUNDLE_REKOR_FULCIO_CT_V1",
	}, nil, errors.New("Rekor inclusion proof invalid"))
	var classified classifiedError
	if !errors.As(attestation, &classified) || classified.class != "SOURCE_ATTESTATION_INVALID" {
		t.Fatalf("attestation class = %v", attestation)
	}

	path := filepath.Join(t.TempDir(), "failure-receipt.json")
	output, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	cause := classifiedError{"SOURCE_CAPTURE_PUBLICATION_FAILED", errors.New("CAS fsync failed")}
	if err := emitFailure(options{receiptFD: int(output.Fd()), site: "HOST_I"}, []byte("{}"), nil, nil, cause); !errors.Is(err, cause) {
		t.Fatalf("emit failure error = %v", err)
	}
	if err := output.Close(); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	receipt, err := decodeObject(raw)
	if err != nil {
		t.Fatal(err)
	}
	if got := stringValue(receipt, "failure_class"); got != "SOURCE_CAPTURE_PUBLICATION_FAILED" {
		t.Fatalf("publication class = %q", got)
	}
}

func TestWebPKIResidualProfilesAreExactAndFailClosed(t *testing.T) {
	payload := []byte("council-pinned source bytes\n")
	root, err := os.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	stage, err := stageBytes(int(root.Fd()), payload, "SL-UNSIGNED", "SL-UNSIGNED", "SOURCE_ARCHIVE")
	if err != nil {
		t.Fatal(err)
	}
	defer stage.file.Close()
	stages := []stagedObject{stage}
	byDigest := map[string]int{stage.sha256: 0}
	base := sourceModel{
		expectedSHA256: stage.sha256, expectedBytes: stage.bytes,
		authenticationMode: "WEBPKI_PLUS_COUNCIL_SHA256", value: map[string]any{},
	}
	if err := verifyWebPKIProfile(base, stages, byDigest); err != nil {
		t.Fatal(err)
	}
	mutated := base
	mutated.authenticationMode = "WEBPKI_ATTACKER_SELECTED_PROFILE"
	if err := verifyWebPKIProfile(mutated, stages, byDigest); err == nil {
		t.Fatal("unregistered WebPKI substring mode accepted")
	}
	mutated.authenticationMode = "WEBPKI_PLUS_COUNCIL_SHA256_AND_VCS"
	if err := verifyWebPKIProfile(mutated, stages, byDigest); err == nil {
		t.Fatal("VCS profile without frozen VCS identity accepted")
	}
	mutated.value = map[string]any{
		"vcs_repository": "https://github.com/example/project.git", "vcs_ref": "refs/tags/v1",
		"peeled_commit": strings.Repeat("a", 40), "tree": strings.Repeat("b", 40),
	}
	if err := verifyWebPKIProfile(mutated, stages, byDigest); err != nil {
		t.Fatal(err)
	}
	mutated.authenticationMode = "WEBPKI_PLUS_COUNCIL_SHA256_AND_ANNOTATED_TAG_RELEASE_ASSET_TREE"
	if err := verifyWebPKIProfile(mutated, stages, byDigest); err == nil {
		t.Fatal("release-asset profile without selected projection accepted")
	}
}

func TestWebPKIDualUpstreamCommitAcceptsExactCommitBindingAndRejectsDrift(t *testing.T) {
	payload := []byte("dual-upstream source bytes\n")
	root, err := os.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	stage, err := stageBytes(int(root.Fd()), payload, "SL-GO-1_4-MAINTAINED", "SL-GO-1_4-MAINTAINED", "SOURCE_ARCHIVE")
	if err != nil {
		t.Fatal(err)
	}
	defer stage.file.Close()
	stages := []stagedObject{stage}
	byDigest := map[string]int{stage.sha256: 0}
	commit := strings.Repeat("a", 40)
	source := sourceModel{
		expectedSHA256:     stage.sha256,
		expectedBytes:      stage.bytes,
		authenticationMode: "WEBPKI_PLUS_COUNCIL_SHA256_AND_DUAL_UPSTREAM_COMMIT",
		origin:             "https://github.com",
		path:               "/golang/go/archive/" + commit + ".tar.gz",
		terminalHost:       "codeload.github.com",
		terminalPath:       "/golang/go/tar.gz/" + commit,
		value: map[string]any{
			"vcs_repository": "https://go.googlesource.com/go",
			"vcs_ref":        commit,
			"tag_object":     "",
			"peeled_commit":  "",
			"tree":           "",
		},
	}
	if err := verifyWebPKIProfile(source, stages, byDigest); err != nil {
		t.Fatal(err)
	}
	cloneValue := func() map[string]any {
		cloned := make(map[string]any, len(source.value))
		for key, value := range source.value {
			cloned[key] = value
		}
		return cloned
	}
	tests := []struct {
		name   string
		mutate func(*sourceModel)
	}{
		{
			name: "terminal path commit drift",
			mutate: func(mutated *sourceModel) {
				mutated.terminalPath = "/golang/go/tar.gz/" + strings.Repeat("b", 40)
			},
		},
		{
			name: "initial path commit drift",
			mutate: func(mutated *sourceModel) {
				mutated.path = "/golang/go/archive/" + strings.Repeat("b", 40) + ".tar.gz"
			},
		},
		{
			name: "same upstream",
			mutate: func(mutated *sourceModel) {
				mutated.value = cloneValue()
				mutated.value["vcs_repository"] = "https://GITHUB.com/golang/go"
			},
		},
		{
			name: "non-hex commit",
			mutate: func(mutated *sourceModel) {
				mutated.value = cloneValue()
				mutated.value["vcs_ref"] = strings.Repeat("z", 40)
			},
		},
		{
			name: "unexpected annotated-tag identity",
			mutate: func(mutated *sourceModel) {
				mutated.value = cloneValue()
				mutated.value["peeled_commit"] = commit
			},
		},
		{
			name: "non-HTTPS archive origin",
			mutate: func(mutated *sourceModel) {
				mutated.origin = "http://github.com"
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			mutated := source
			test.mutate(&mutated)
			if err := verifyWebPKIProfile(mutated, stages, byDigest); err == nil {
				t.Fatal("dual-upstream profile accepted identity drift")
			}
		})
	}
}

func TestPEP740ProvenanceVerifiesFrozenPublisherRekorAndFulcioCT(t *testing.T) {
	provenance, err := os.ReadFile("testdata/markupsafe-3.0.3.provenance.json")
	if err != nil {
		t.Fatal(err)
	}
	trustedRoot, err := os.ReadFile("testdata/sigstore-trusted-root-6494e21e.json")
	if err != nil {
		t.Fatal(err)
	}
	rootDirectory := t.TempDir()
	rootFile, err := os.Open(rootDirectory)
	if err != nil {
		t.Fatal(err)
	}
	defer rootFile.Close()
	provenanceStage, err := stageBytes(int(rootFile.Fd()), provenance, "SL-MARKUPSAFE-3_0_3", "AUTH-MARKUPSAFE-3_0_3-PROVENANCE", "PEP_740_PROVENANCE")
	if err != nil {
		t.Fatal(err)
	}
	defer provenanceStage.file.Close()
	rootStage, err := stageBytes(int(rootFile.Fd()), trustedRoot, "SL-MARKUPSAFE-3_0_3", "AUTH-SIGSTORE-TRUST-ROOT-6494E21E", "SIGSTORE_TRUST_ROOT")
	if err != nil {
		t.Fatal(err)
	}
	defer rootStage.file.Close()
	identity := "PEP740_GITHUB|repository=pallets/markupsafe|workflow=publish.yaml|environment=publish|ref=refs/tags/3.0.3"
	source := sourceModel{
		sourceID: "SL-MARKUPSAFE-3_0_3", expectedSHA256: "722695808f4b6457b320fdc131280796bdceb04ab50fe1795cd540799ebe1698",
		authenticationMode: "PEP_740_DSSE_REKOR_FULCIO_CT_V1", value: map[string]any{"filename": "markupsafe-3.0.3.tar.gz"},
		authenticationObjects: []map[string]any{
			{"kind": "PEP_740_PROVENANCE", "sha256": provenanceStage.sha256, "signer_fingerprint": identity},
			{"kind": "SIGSTORE_TRUST_ROOT", "sha256": rootStage.sha256, "signer_fingerprint": sigstoreTrustFingerprint},
		},
	}
	stages := []stagedObject{provenanceStage, rootStage}
	byDigest := map[string]int{provenanceStage.sha256: 0, rootStage.sha256: 1}
	if err := verifyStructuredProvenance(source, stages, byDigest); err != nil {
		t.Fatal(err)
	}

	mutatedIdentity := source
	mutatedIdentity.authenticationObjects = []map[string]any{
		{"kind": "PEP_740_PROVENANCE", "sha256": provenanceStage.sha256, "signer_fingerprint": strings.Replace(identity, "pallets/markupsafe", "attacker/repository", 1)},
		{"kind": "SIGSTORE_TRUST_ROOT", "sha256": rootStage.sha256, "signer_fingerprint": sigstoreTrustFingerprint},
	}
	if err := verifyStructuredProvenance(mutatedIdentity, stages, byDigest); err == nil {
		t.Fatal("publisher identity mutation accepted")
	}

	var mutatedDocument map[string]any
	decoder := json.NewDecoder(bytes.NewReader(provenance))
	decoder.UseNumber()
	if err := decoder.Decode(&mutatedDocument); err != nil {
		t.Fatal(err)
	}
	entry := mutatedDocument["attestation_bundles"].([]any)[0].(map[string]any)["attestations"].([]any)[0].(map[string]any)["verification_material"].(map[string]any)["transparency_entries"].([]any)[0].(map[string]any)
	delete(entry, "inclusionProof")
	mutatedRaw, err := canonicalValue(mutatedDocument)
	if err != nil {
		t.Fatal(err)
	}
	mutatedStage, err := stageBytes(int(rootFile.Fd()), mutatedRaw, "SL-MARKUPSAFE-3_0_3", "AUTH-MARKUPSAFE-3_0_3-PROVENANCE-MUTATED", "PEP_740_PROVENANCE")
	if err != nil {
		t.Fatal(err)
	}
	defer mutatedStage.file.Close()
	mutatedProof := source
	mutatedProof.authenticationObjects = []map[string]any{
		{"kind": "PEP_740_PROVENANCE", "sha256": mutatedStage.sha256, "signer_fingerprint": identity},
		{"kind": "SIGSTORE_TRUST_ROOT", "sha256": rootStage.sha256, "signer_fingerprint": sigstoreTrustFingerprint},
	}
	if err := verifyStructuredProvenance(mutatedProof, []stagedObject{mutatedStage, rootStage}, map[string]int{mutatedStage.sha256: 0, rootStage.sha256: 1}); err == nil {
		t.Fatal("missing Rekor inclusion proof accepted")
	}
}

func TestDynamicPEP740ProvenanceVerifiesStableCoreAndCurrentInclusionProof(t *testing.T) {
	provenance, err := os.ReadFile("testdata/markupsafe-3.0.3.provenance.json")
	if err != nil {
		t.Fatal(err)
	}
	trustedRoot, err := os.ReadFile("testdata/sigstore-trusted-root-6494e21e.json")
	if err != nil {
		t.Fatal(err)
	}
	rootFile, err := os.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer rootFile.Close()
	provenanceStage, err := stageBytes(
		int(rootFile.Fd()), provenance, "SL-MARKUPSAFE-3_0_3",
		"AUTH-MARKUPSAFE-3_0_3-PROVENANCE", "PEP_740_PROVENANCE_DYNAMIC_INCLUSION_PROOF",
	)
	if err != nil {
		t.Fatal(err)
	}
	defer provenanceStage.file.Close()
	rootStage, err := stageBytes(
		int(rootFile.Fd()), trustedRoot, "SL-MARKUPSAFE-3_0_3",
		"AUTH-SIGSTORE-TRUST-ROOT-6494E21E", "SIGSTORE_TRUST_ROOT",
	)
	if err != nil {
		t.Fatal(err)
	}
	defer rootStage.file.Close()
	identity := "PEP740_GITHUB|repository=pallets/markupsafe|workflow=publish.yaml|environment=publish|ref=refs/tags/3.0.3"
	provenanceObject := map[string]any{
		"object_id": "AUTH-MARKUPSAFE-3_0_3-PROVENANCE", "kind": "PEP_740_PROVENANCE_DYNAMIC_INCLUSION_PROOF",
		"origin": "https://pypi.org", "path": "/integrity/MarkupSafe/3.0.3/markupsafe-3.0.3.tar.gz/provenance",
		"bytes": json.Number("16777216"), "sha256": markupSafePEP740CoreSHA,
		"verification_profile": "PEP_740_DSSE_REKOR_FULCIO_CT_STABLE_CORE_V1", "signer_fingerprint": identity,
	}
	trustObject := map[string]any{
		"object_id": "AUTH-SIGSTORE-TRUST-ROOT-6494E21E", "kind": "SIGSTORE_TRUST_ROOT",
		"bytes": json.Number(strconv.FormatUint(rootStage.bytes, 10)), "sha256": rootStage.sha256,
		"signer_fingerprint": sigstoreTrustFingerprint,
	}
	source := sourceModel{
		sourceID: "SL-MARKUPSAFE-3_0_3", expectedBytes: 80313,
		expectedSHA256:        "722695808f4b6457b320fdc131280796bdceb04ab50fe1795cd540799ebe1698",
		authenticationMode:    "PEP_740_DSSE_REKOR_FULCIO_CT_STABLE_CORE_V1",
		value:                 map[string]any{"filename": "markupsafe-3.0.3.tar.gz"},
		authenticationObjects: []map[string]any{provenanceObject, trustObject},
	}
	stages := []stagedObject{provenanceStage, rootStage}
	byDigest := map[string]int{markupSafePEP740CoreSHA: 0, rootStage.sha256: 1}
	if err := verifyAuthentication(source, stages, byDigest, nil); err != nil {
		t.Fatal(err)
	}

	var mutatedDocument map[string]any
	decoder := json.NewDecoder(bytes.NewReader(provenance))
	decoder.UseNumber()
	if err := decoder.Decode(&mutatedDocument); err != nil {
		t.Fatal(err)
	}
	entry := mutatedDocument["attestation_bundles"].([]any)[0].(map[string]any)["attestations"].([]any)[0].(map[string]any)["verification_material"].(map[string]any)["transparency_entries"].([]any)[0].(map[string]any)
	entry["inclusionProof"].(map[string]any)["rootHash"] = base64.StdEncoding.EncodeToString(make([]byte, sha256.Size))
	mutatedRaw, err := canonicalValue(mutatedDocument)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := pep740StableCoreSHA256(mutatedRaw); err != nil || got != markupSafePEP740CoreSHA {
		t.Fatalf("dynamic inclusion proof mutation changed stable core: digest=%s err=%v", got, err)
	}
	mutatedStage, err := stageBytes(
		int(rootFile.Fd()), mutatedRaw, "SL-MARKUPSAFE-3_0_3",
		"AUTH-MARKUPSAFE-3_0_3-PROVENANCE", "PEP_740_PROVENANCE_DYNAMIC_INCLUSION_PROOF",
	)
	if err != nil {
		t.Fatal(err)
	}
	defer mutatedStage.file.Close()
	if err := verifyAuthentication(
		source, []stagedObject{mutatedStage, rootStage}, byDigest, nil,
	); err == nil {
		t.Fatal("cryptographically invalid dynamic inclusion proof accepted")
	}
}

func TestPEP740ProvenanceVerifiesFrozenPackagingPublisher(t *testing.T) {
	provenance, err := os.ReadFile("testdata/packaging-26.2.provenance.json")
	if err != nil {
		t.Fatal(err)
	}
	trustedRoot, err := os.ReadFile("testdata/sigstore-trusted-root-6494e21e.json")
	if err != nil {
		t.Fatal(err)
	}
	rootFile, err := os.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer rootFile.Close()
	provenanceStage, err := stageBytes(int(rootFile.Fd()), provenance, "SL-PACKAGING-26_2", "AUTH-PACKAGING-26_2-PROVENANCE", "PEP_740_PROVENANCE")
	if err != nil {
		t.Fatal(err)
	}
	defer provenanceStage.file.Close()
	rootStage, err := stageBytes(int(rootFile.Fd()), trustedRoot, "SL-PACKAGING-26_2", "AUTH-SIGSTORE-TRUST-ROOT-6494E21E", "SIGSTORE_TRUST_ROOT")
	if err != nil {
		t.Fatal(err)
	}
	defer rootStage.file.Close()
	identity := "PEP740_GITHUB|repository=pypa/packaging|workflow=publish.yml|environment=pypi|ref=refs/heads/main"
	source := sourceModel{
		sourceID: "SL-PACKAGING-26_2", expectedSHA256: "ff452ff5a3e828ce110190feff1178bb1f2ea2281fa2075aadb987c2fb221661",
		authenticationMode: "PEP_740_DSSE_REKOR_FULCIO_CT_V1", value: map[string]any{"filename": "packaging-26.2.tar.gz"},
		authenticationObjects: []map[string]any{
			{"kind": "PEP_740_PROVENANCE", "sha256": provenanceStage.sha256, "signer_fingerprint": identity},
			{"kind": "SIGSTORE_TRUST_ROOT", "sha256": rootStage.sha256, "signer_fingerprint": sigstoreTrustFingerprint},
		},
	}
	stages := []stagedObject{provenanceStage, rootStage}
	byDigest := map[string]int{provenanceStage.sha256: 0, rootStage.sha256: 1}
	if err := verifyStructuredProvenance(source, stages, byDigest); err != nil {
		t.Fatal(err)
	}
}

func TestSigstoreBundleVerifiesFrozenPythonIdentityRekorAndFulcioCT(t *testing.T) {
	bundle, err := os.ReadFile("testdata/python-3.14.6.sigstore.json")
	if err != nil {
		t.Fatal(err)
	}
	trustedRoot, err := os.ReadFile("testdata/sigstore-trusted-root-6494e21e.json")
	if err != nil {
		t.Fatal(err)
	}
	rootFile, err := os.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer rootFile.Close()
	bundleStage, err := stageBytes(int(rootFile.Fd()), bundle, "SL-PYTHON-3_14_6", "SIG-PYTHON-3_14_6", "SIGSTORE_BUNDLE")
	if err != nil {
		t.Fatal(err)
	}
	defer bundleStage.file.Close()
	rootStage, err := stageBytes(int(rootFile.Fd()), trustedRoot, "SL-PYTHON-3_14_6", "AUTH-SIGSTORE-TRUST-ROOT-6494E21E", "SIGSTORE_TRUST_ROOT")
	if err != nil {
		t.Fatal(err)
	}
	defer rootStage.file.Close()
	identity := "SIGSTORE_BUNDLE|fulcio_san=hugo@python.org|oidc_issuer=https://github.com/login/oauth|serial=2E479E1D52DE6F378A5FED3770CE63F240E18928|validity_start=2026-06-10T13:11:12Z|validity_end=2026-06-10T13:21:12Z|rekor_log_id=wNI9atQGlz+VWfO6LRygH4QUfY/8W4RFwiT5i5WRgB0=|rekor_log_index=1779450776|integrated_time=1781097073|rekor_kind=hashedrekord/0.0.1"
	source := sourceModel{
		sourceID: "SL-PYTHON-3_14_6", expectedSHA256: "143b1dddefaec3bd2e21e3b839b34a2b7fb9842272883c576420d605e9f30c63",
		authenticationMode: "SIGSTORE_BUNDLE_REKOR_FULCIO_CT_V1", value: map[string]any{"filename": "Python-3.14.6.tar.xz"},
		authenticationObjects: []map[string]any{
			{"kind": "SIGSTORE_BUNDLE", "sha256": bundleStage.sha256, "signer_fingerprint": identity},
			{"kind": "SIGSTORE_TRUST_ROOT", "sha256": rootStage.sha256, "signer_fingerprint": sigstoreTrustFingerprint},
		},
	}
	stages := []stagedObject{bundleStage, rootStage}
	byDigest := map[string]int{bundleStage.sha256: 0, rootStage.sha256: 1}
	if err := verifyStructuredProvenance(source, stages, byDigest); err != nil {
		t.Fatal(err)
	}
	mutated := source
	mutated.authenticationObjects = []map[string]any{
		{"kind": "SIGSTORE_BUNDLE", "sha256": bundleStage.sha256, "signer_fingerprint": strings.Replace(identity, "hugo@python.org", "attacker@example.org", 1)},
		{"kind": "SIGSTORE_TRUST_ROOT", "sha256": rootStage.sha256, "signer_fingerprint": sigstoreTrustFingerprint},
	}
	if err := verifyStructuredProvenance(mutated, stages, byDigest); err == nil {
		t.Fatal("Python Fulcio identity mutation accepted")
	}
}

func minimalRecipe(t *testing.T) map[string]any {
	t.Helper()
	authIDs := []string{"AUTH-RUST-1971-MANIFEST", "AUTH-RUST-1971-SIGNATURE", "AUTH-RUST-RELEASE-KEY", "SL-RUST-1_97_1", "AUTH-RUST-1971-SIDECAR"}
	authKinds := []string{"MANIFEST", "SIGNATURE", "KEY", "SOURCE_ARCHIVE", "SIDECAR"}
	authPaths := []string{"/dist/channel-rust-1.97.1.toml", "/dist/channel-rust-1.97.1.toml.asc", "/rust-key.gpg.ascii", "/dist/2026-07-16/rustc-1.97.1-src.tar.xz", "/dist/2026-07-16/rustc-1.97.1-src.tar.xz.sha256"}
	authBytes := []string{"845916", "801", "5326", "242787896", "90"}
	authDigests := []string{
		"03569b1886ceb5c05276b50c8431ab111de944cd6140fe1fa7d821dd8e0f29cf",
		"14553bf89b963f1d1f0a92413b91510ed43f8d50c68fe665763747d815022017",
		"e54b09a439647e006b4831eec9785cbaaf3e07ab371c3a6ee6a68e1bdb9fbc6b",
		"0ed06fdaffd4722a7702e0b4eebfafc897ab8f513e8e1b247cdd7e5c6df6ded2",
		"42bbd1473d90ff4c54f831ece8e0dae15b7d83c0a5f918a3e274fc780040b503",
	}
	authentication := make([]any, 0, len(authIDs))
	for index := range authIDs {
		auth := map[string]any{
			"ordinal": json.Number(strconv.Itoa(index)), "object_id": authIDs[index], "kind": authKinds[index],
			"origin": "https://static.rust-lang.org", "path": authPaths[index], "bytes": json.Number(authBytes[index]),
			"sha256": authDigests[index], "authority_role": "RUST_RELEASE_AUTHORITY",
			"signer_fingerprint": "108F66205EAEB0AAA8DD5E1C85AB96E6FA1BE5FE", "verification_profile": "OPENPGP_V1",
		}
		auth["row_id"] = objectID("tetra.release.authentication-object.v1", auth, "row_id")
		authentication = append(authentication, auth)
	}
	row := map[string]any{
		"ordinal": json.Number("0"), "source_id": "SL-RUST-1_97_1", "kind": "ARCHIVE", "project": "rust",
		"version": "1.97.1", "filename": "rustc-1.97.1-src.tar.xz", "initial_origin": "https://static.rust-lang.org",
		"initial_path": "/dist/2026-07-16/rustc-1.97.1-src.tar.xz", "redirect_count": json.Number("0"), "redirects": []any{},
		"terminal_host": "static.rust-lang.org", "terminal_path": "/dist/2026-07-16/rustc-1.97.1-src.tar.xz", "expected_size": json.Number("242787896"),
		"sha256":              "0ed06fdaffd4722a7702e0b4eebfafc897ab8f513e8e1b247cdd7e5c6df6ded2",
		"authentication_mode": "OPENPGP_SIGNED_CHANNEL_MANIFEST_PLUS_SOURCE_SHA256_V1", "authentication_object_count": json.Number("5"),
		"authentication_objects": authentication, "index_origin": "https://static.rust-lang.org", "index_path": "/dist/channel-rust-1.97.1.toml",
		"selected_row_size": json.Number("242787896"), "selected_row_sha256": "0ed06fdaffd4722a7702e0b4eebfafc897ab8f513e8e1b247cdd7e5c6df6ded2",
		"vcs_repository": "https://github.com/rust-lang/rust", "vcs_ref": "refs/tags/1.97.1",
		"tag_object": "bd3cd8fdf9945e13d317642df03363bfa1b4c30e", "peeled_commit": "8bab26f4f68e0e26f0bb7960be334d5b520ea452", "tree": "80301eeea621f74e1f9eedb2aea738a3c9ffa590",
		"verification_level": "AUDIT_BYTES_VERIFIED", "direct_consumer_count": json.Number("2"), "direct_consumers": []any{"V1-000B", "V1-000"},
		"invalidation_descendant_count": json.Number("0"), "invalidation_descendants": []any{},
	}
	row["row_id"] = objectID("tetra.release.native-bootstrap-source-row.v2", row, "row_id")
	registryRaw, err := os.ReadFile(filepath.Join("..", "..", "..", "docs", "release", "v1_0", "native-command-source-registry.v1.json"))
	if err != nil {
		t.Fatal(err)
	}
	var registry map[string]any
	decoder := json.NewDecoder(bytes.NewReader(registryRaw))
	decoder.UseNumber()
	if err := decoder.Decode(&registry); err != nil {
		t.Fatal(err)
	}
	rules := make([]any, 3)
	ruleParameters := [][]any{
		{"binary_all_source_id=SL-RUST-1_97_1", "binary_amd64_source_id=SL-RUST-1_97_1", "sources_source_id=SL-RUST-1_97_1", "snapshot_origin=https://snapshot.debian.org", "snapshot_prefix=/archive/debian/20260715T000000Z", "root_packages=bash"},
		{"repository_source_id=SL-RUST-1_97_1", "manifest_path=steps/manifest", "steps_root=steps", "cut_step=gcc-10.5.0", "mirror_origin=https://live-bootstrap.stikonas.eu", "mirror_policy=EXACT_HTTPS_CONTENT_MIRROR_V1"},
		{"repository_source_id=SL-RUST-1_97_1", "tag_ref=refs/tags/v1", "tag_object=8bab26f4f68e0e26f0bb7960be334d5b520ea452", "tag_target=8bab26f4f68e0e26f0bb7960be334d5b520ea452", "commit=8bab26f4f68e0e26f0bb7960be334d5b520ea452", "commit_time_unix=1783990773", "tree=80301eeea621f74e1f9eedb2aea738a3c9ffa590", "prefix=fixture/", "output_source_id=SL-FIXTURE-NORMALIZED", "output_sha256=0ed06fdaffd4722a7702e0b4eebfafc897ab8f513e8e1b247cdd7e5c6df6ded2", "project=fixture", "version=1"},
	}
	for index, kind := range []string{"DEBIAN_SIGNED_DEPENDENCY_CLOSURE_V1", "LIVE_BOOTSTRAP_REACHABLE_SOURCE_CLOSURE_V1", "NORMALIZED_GIT_ARCHIVE_V1"} {
		rule := map[string]any{
			"ordinal": json.Number(strconv.Itoa(index)), "kind": kind,
			"root_source_id_count": json.Number("1"), "root_source_ids": []any{"SL-RUST-1_97_1"},
			"parameter_count": json.Number(strconv.Itoa(len(ruleParameters[index]))), "parameters": ruleParameters[index],
			"maximum_output_rows": json.Number("1"), "direct_consumer_count": json.Number("1"),
			"direct_consumers": []any{"V1-000H"}, "invalidation_descendant_count": json.Number("1"),
			"invalidation_descendants": []any{"V1-000H"},
		}
		rule["row_id"] = objectID("tetra.release.source-derivation-rule.v1", rule, "row_id")
		rules[index] = rule
	}
	plan := map[string]any{
		"schema":      "https://tetra-lang.org/schemas/release/native-bootstrap-acquisition-plan.v1.schema.json",
		"decision_id": legacyDecisionID, "generation": json.Number("1"), "literal_row_count": json.Number("1"),
		"literal_rows":                []any{row},
		"ordered_literal_rows_sha256": orderedDigest("tetra.release.native-bootstrap-acquisition-plan.v1.ordered-literal-rows", []any{row}),
		"derivation_rule_count":       json.Number("3"), "derivation_rules": rules,
		"ordered_derivation_rules_sha256": orderedDigest("tetra.release.native-bootstrap-acquisition-plan.v1.ordered-derivation-rules", rules),
		"limits":                          defaultLimitProfile(), "nonclaims": captureNonclaims(),
	}
	plan["plan_id"] = objectID("tetra.release.native-bootstrap-acquisition-plan.v1", plan, "plan_id")
	recipe := map[string]any{
		"schema": legacyRecipeSchema, "decision_id": legacyDecisionID, "generation": json.Number("1"),
		"command_registry": registry, "acquisition_plan": plan, "patch_set": minimalPatchSet(),
		"deterministic_environment": "V1", "phase_c": []any{}, "phase_p": []any{},
		"rust_chain": "V1", "go_chain": []any{}, "command_row_count": json.Number("0"), "command_rows": []any{},
		"test_row_count": json.Number("0"), "test_rows": []any{}, "lane_row_count": json.Number("0"), "lane_rows": []any{},
		"limits": defaultLimitProfile(), "nonclaims": captureNonclaims(),
	}
	recipe["recipe_id"] = objectID("tetra.release.native-bootstrap-recipe.v3", recipe, "recipe_id")
	return recipe
}

func minimalPatchSet() map[string]any {
	paths := []string{
		"tools/native-bootstrap/patches/rust/0001-hermetic-vendor-only.patch",
		"tools/native-bootstrap/patches/rust/0002-reproducible-bootstrap-paths.patch",
		"tools/native-bootstrap/patches/rust/0003-causal-stage0-only.patch",
	}
	contracts := []string{
		"reject every dist, Cargo, Git, LLVM, and network acquisition and accept only the sealed vendored closure",
		"remap every source and build path, sort object and archive generation, and remove wall clock, hostname, random, locale, and host-path influence",
		"remove binary-stage0 acquisition and accept only sealed compiler and Cargo fds from the immediately preceding source-built stage",
	}
	patches := make([]any, 0, 3)
	for index := range paths {
		patch := map[string]any{
			"ordinal": json.Number(strconv.Itoa(index)), "path": paths[index], "target_stage": "RUST_BOOTSTRAP",
			"bytes": json.Number("1"), "sha256": strings.Repeat(string(rune('a'+index)), 64),
			"semantic_contract": contracts[index], "positive_test_count": json.Number("1"), "positive_tests": []any{"positive"},
			"negative_test_count": json.Number("1"), "negative_tests": []any{"negative"},
		}
		patch["row_id"] = objectID("tetra.release.native-patch-row.v1", patch, "row_id")
		patches = append(patches, patch)
	}
	result := map[string]any{
		"schema":      "https://tetra-lang.org/schemas/release/native-patch-set.v1.schema.json",
		"decision_id": "TD-010F-A8-PRODUCT-CAPSULE-V3", "patch_count": json.Number("3"), "patches": patches,
		"ordered_rows_sha256": orderedDigest("tetra.release.native-patch-set.v1.ordered-rows", patches),
		"limits":              defaultLimitProfile(), "nonclaims": captureNonclaims(),
	}
	result["patch_set_id"] = objectID("tetra.release.native-patch-set.v1", result, "patch_set_id")
	return result
}

func canonicalForTest(t *testing.T, value any) []byte {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	canonical, err := canonicalJSON(raw, recipeByteLimit)
	if err != nil {
		t.Fatal(err)
	}
	return canonical
}

func cloneMap(t *testing.T, value map[string]any) map[string]any {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var result map[string]any
	if err := decoder.Decode(&result); err != nil {
		t.Fatal(err)
	}
	return result
}

func pgpRSAFixture(t *testing.T, data []byte) ([]byte, []byte, string) {
	return pgpRSAFixtureWithHash(t, data, crypto.SHA256)
}

func pgpRSAFixtureWithHash(
	t *testing.T,
	data []byte,
	algorithm crypto.Hash,
) ([]byte, []byte, string) {
	t.Helper()
	randomized := false
	config := &openpgppacket.Config{
		Rand: rand.Reader, DefaultHash: crypto.SHA256, RSABits: 1024,
		Time:                                  func() time.Time { return time.Unix(1783987200, 0).UTC() },
		NonDeterministicSignaturesViaNotation: &randomized,
	}
	entity, err := openpgp.NewEntity("Tetra fixture", "", "fixture@tetra.invalid", config)
	if err != nil {
		t.Fatal(err)
	}
	var keyring, signature bytes.Buffer
	if err := entity.Serialize(&keyring); err != nil {
		t.Fatal(err)
	}
	if algorithm == crypto.SHA256 {
		if err := openpgp.DetachSign(&signature, entity, bytes.NewReader(data), config); err != nil {
			t.Fatal(err)
		}
	} else {
		signingKey, ok := entity.SigningKeyById(config.Now(), 0)
		if !ok || signingKey.PrivateKey == nil {
			t.Fatal("fixture signing key is unavailable")
		}
		issuerKeyID := signingKey.PublicKey.KeyId
		packet := &openpgppacket.Signature{
			Version: signingKey.PublicKey.Version, SigType: openpgppacket.SigTypeBinary,
			PubKeyAlgo: signingKey.PublicKey.PubKeyAlgo, Hash: algorithm,
			CreationTime: config.Now(), IssuerKeyId: &issuerKeyID,
			IssuerFingerprint: signingKey.PublicKey.Fingerprint,
		}
		hasher := algorithm.New()
		_, _ = hasher.Write(data)
		if err := packet.Sign(hasher, signingKey.PrivateKey, config); err != nil {
			t.Fatal(err)
		}
		if err := packet.Serialize(&signature); err != nil {
			t.Fatal(err)
		}
	}
	return keyring.Bytes(), signature.Bytes(), strings.ToUpper(hex.EncodeToString(entity.PrimaryKey.Fingerprint[:]))
}

func pgpRSASigningSubkeyFixture(t *testing.T, data []byte) ([]byte, []byte, string, string) {
	return pgpRSASigningSubkeyFixtureWithPrimarySigning(t, data, true)
}

func pgpRSASigningSubkeyFixtureWithPrimarySigning(
	t *testing.T,
	data []byte,
	primaryCanSign bool,
) ([]byte, []byte, string, string) {
	return pgpRSASigningSubkeyFixtureAtWithPrimarySigning(t, data, 0, 0, primaryCanSign)
}

func pgpRSASigningSubkeyFixtureAt(
	t *testing.T,
	data []byte,
	keyLifetimeSecs uint32,
	signingOffset time.Duration,
) ([]byte, []byte, string, string) {
	return pgpRSASigningSubkeyFixtureAtWithPrimarySigning(
		t, data, keyLifetimeSecs, signingOffset, true,
	)
}

func pgpRSASigningSubkeyFixtureAtWithPrimarySigning(
	t *testing.T,
	data []byte,
	keyLifetimeSecs uint32,
	signingOffset time.Duration,
	primaryCanSign bool,
) ([]byte, []byte, string, string) {
	t.Helper()
	randomized := false
	creationTime := time.Unix(1783987200, 0).UTC()
	config := &openpgppacket.Config{
		Rand: rand.Reader, DefaultHash: crypto.SHA256, RSABits: 1024,
		Time:                                  func() time.Time { return creationTime },
		KeyLifetimeSecs:                       keyLifetimeSecs,
		NonDeterministicSignaturesViaNotation: &randomized,
	}
	entity, err := openpgp.NewEntity("Tetra subkey fixture", "", "subkey@tetra.invalid", config)
	if err != nil {
		t.Fatal(err)
	}
	if err := entity.AddSigningSubkey(config); err != nil {
		t.Fatal(err)
	}
	if !primaryCanSign {
		for _, identity := range entity.Identities {
			identity.SelfSignature.FlagsValid = true
			identity.SelfSignature.FlagSign = false
			identity.SelfSignature.FlagCertify = true
			if err := identity.SelfSignature.SignUserId(
				identity.UserId.Id, entity.PrimaryKey, entity.PrivateKey, config,
			); err != nil {
				t.Fatal(err)
			}
		}
	}
	signingSubkey := entity.Subkeys[len(entity.Subkeys)-1]
	signingConfig := *config
	signingConfig.Time = func() time.Time { return creationTime.Add(signingOffset) }
	issuerKeyID := signingSubkey.PublicKey.KeyId
	packet := &openpgppacket.Signature{
		Version: signingSubkey.PublicKey.Version, SigType: openpgppacket.SigTypeBinary,
		PubKeyAlgo: signingSubkey.PublicKey.PubKeyAlgo, Hash: crypto.SHA256,
		CreationTime: signingConfig.Now(), IssuerKeyId: &issuerKeyID,
		IssuerFingerprint: signingSubkey.PublicKey.Fingerprint,
	}
	hasher := crypto.SHA256.New()
	_, _ = hasher.Write(data)
	if err := packet.Sign(hasher, signingSubkey.PrivateKey, &signingConfig); err != nil {
		t.Fatal(err)
	}
	var keyring, signature bytes.Buffer
	if err := entity.Serialize(&keyring); err != nil {
		t.Fatal(err)
	}
	if err := packet.Serialize(&signature); err != nil {
		t.Fatal(err)
	}
	return keyring.Bytes(), signature.Bytes(),
		strings.ToUpper(hex.EncodeToString(entity.PrimaryKey.Fingerprint[:])),
		strings.ToUpper(hex.EncodeToString(signingSubkey.PublicKey.Fingerprint[:]))
}

func barePGPRSAFixture(t *testing.T, data []byte) ([]byte, []byte, string) {
	t.Helper()
	config := &openpgppacket.Config{
		Rand: rand.Reader, DefaultHash: crypto.SHA256, RSABits: 1024,
		Time: func() time.Time { return time.Unix(1783987200, 0).UTC() },
	}
	entity, err := openpgp.NewEntity("Tetra bare fixture", "", "bare@tetra.invalid", config)
	if err != nil {
		t.Fatal(err)
	}
	var keyring, signature bytes.Buffer
	if err := entity.PrimaryKey.Serialize(&keyring); err != nil {
		t.Fatal(err)
	}
	if err := openpgp.DetachSign(&signature, entity, bytes.NewReader(data), config); err != nil {
		t.Fatal(err)
	}
	return keyring.Bytes(), signature.Bytes(), strings.ToUpper(hex.EncodeToString(entity.PrimaryKey.Fingerprint[:]))
}

func dnsFixtureResponse(query []byte, alias string) ([]byte, error) {
	framed := len(query) >= 2 && int(binary.BigEndian.Uint16(query[:2])) == len(query)-2
	if framed {
		query = query[2:]
	}
	if len(query) < 17 {
		return nil, errors.New("DNS fixture query truncated")
	}
	offset := 12
	for {
		if offset >= len(query) {
			return nil, errors.New("DNS fixture name truncated")
		}
		length := int(query[offset])
		offset++
		if length == 0 {
			break
		}
		if length > 63 || offset+length > len(query) {
			return nil, errors.New("DNS fixture label invalid")
		}
		offset += length
	}
	if offset+4 > len(query) {
		return nil, errors.New("DNS fixture question truncated")
	}
	questionEnd := offset + 4
	queryType := binary.BigEndian.Uint16(query[offset : offset+2])
	if queryType != 1 && queryType != 28 {
		return nil, fmt.Errorf("DNS fixture query type unsupported: %d", queryType)
	}
	response := append([]byte(nil), query[:questionEnd]...)
	binary.BigEndian.PutUint16(response[2:4], 0x8180)
	binary.BigEndian.PutUint16(response[6:8], 2)
	binary.BigEndian.PutUint16(response[8:10], 0)
	binary.BigEndian.PutUint16(response[10:12], 0)
	aliasWire := dnsFixtureName(alias)
	response = append(response, 0xc0, 0x0c, 0, 5, 0, 1, 0, 0, 0, 0)
	response = binary.BigEndian.AppendUint16(response, uint16(len(aliasWire)))
	response = append(response, aliasWire...)
	response = append(response, aliasWire...)
	response = binary.BigEndian.AppendUint16(response, queryType)
	response = append(response, 0, 1, 0, 0, 0, 0)
	if queryType == 1 {
		response = binary.BigEndian.AppendUint16(response, 4)
		response = append(response, net.ParseIP("8.8.8.8").To4()...)
	} else {
		response = binary.BigEndian.AppendUint16(response, 16)
		response = append(response, net.ParseIP("2001:4860:4860::8888").To16()...)
	}
	if framed {
		framedResponse := make([]byte, 2, len(response)+2)
		binary.BigEndian.PutUint16(framedResponse, uint16(len(response)))
		response = append(framedResponse, response...)
	}
	return response, nil
}

func dnsFixtureQuery(name string, queryType uint16) []byte {
	query := make([]byte, 12)
	binary.BigEndian.PutUint16(query[0:2], 1)
	binary.BigEndian.PutUint16(query[2:4], 0x0100)
	binary.BigEndian.PutUint16(query[4:6], 1)
	query = append(query, dnsFixtureName(name)...)
	query = binary.BigEndian.AppendUint16(query, queryType)
	return binary.BigEndian.AppendUint16(query, 1)
}

func TestAppendTransportObservationsUsesCanonicalJSONNumbers(t *testing.T) {
	prior := map[string]any{
		"ordinal": json.Number("0"), "attempt": json.Number("0"),
	}
	prior["row_id"] = objectID("tetra.release.transport-observation-row.v1", prior, "row_id")
	rows := []map[string]any{
		{"ordinal": 99, "attempt": 99, "source_id": "FIRST"},
		{"ordinal": 99, "attempt": 99, "source_id": "SECOND"},
	}
	observations := appendTransportObservations([]map[string]any{prior}, rows)
	if len(observations) != 3 {
		t.Fatalf("observation count = %d", len(observations))
	}
	for index, row := range observations {
		ordinal, ordinalOK := uintValue(row, "ordinal", uint64(index), uint64(index))
		attempt, attemptOK := uintValue(row, "attempt", uint64(index), uint64(index))
		if !ordinalOK || !attemptOK || ordinal != uint64(index) || attempt != uint64(index) {
			t.Fatalf("observation %d has noncanonical sequence numbers: %#v", index, row)
		}
		if objectID("tetra.release.transport-observation-row.v1", row, "row_id") != stringValue(row, "row_id") {
			t.Fatalf("observation %d row identity mismatch", index)
		}
	}
}

func dnsFixtureName(name string) []byte {
	result := make([]byte, 0, len(name)+2)
	for _, label := range strings.Split(name, ".") {
		result = append(result, byte(len(label)))
		result = append(result, label...)
	}
	return append(result, 0)
}
