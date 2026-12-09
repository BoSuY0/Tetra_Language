//go:build linux && amd64

package command

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"syscall"

	"tetra_language/internal/trustbootstrap"
)

type options struct {
	clusterEnvelope string
	privacyEnvelope string
	clusterUUID     string
	privacyUUID     string
	deploymentUUID  string
	nodeID          uint
	rotateKind      string
	rotateEnvelope  string
}

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(arguments []string, output io.Writer) error {
	flags := flag.NewFlagSet("tetra-trust-provision-v1", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	var value options
	flags.StringVar(&value.clusterEnvelope, "cluster-envelope", "", "epoch-one cluster bootstrap envelope")
	flags.StringVar(&value.privacyEnvelope, "privacy-envelope", "", "epoch-one privacy bootstrap envelope")
	flags.StringVar(&value.clusterUUID, "cluster-uuid", "", "canonical cluster UUIDv4")
	flags.StringVar(&value.privacyUUID, "privacy-domain-uuid", "", "canonical privacy domain UUIDv4")
	flags.StringVar(&value.deploymentUUID, "deployment-uuid", "", "canonical deployment UUIDv4")
	flags.UintVar(&value.nodeID, "node-id", 0, "nonzero node ID")
	flags.StringVar(&value.rotateKind, "rotate-kind", "", "cluster or privacy")
	flags.StringVar(&value.rotateEnvelope, "rotate-envelope", "", "epoch-plus-one bootstrap envelope")
	if err := flags.Parse(arguments); err != nil || flags.NArg() != 0 {
		return errors.New("invalid command arguments")
	}
	if value.rotateKind != "" || value.rotateEnvelope != "" {
		if value.rotateKind == "" || value.rotateEnvelope == "" ||
			value.clusterEnvelope != "" || value.privacyEnvelope != "" ||
			value.clusterUUID != "" || value.privacyUUID != "" ||
			value.deploymentUUID != "" || value.nodeID != 0 {
			return errors.New("rotation arguments cannot be mixed with epoch-one arguments")
		}
		return runRotation(value.rotateKind, value.rotateEnvelope, output)
	}
	clusterEnvelope, privacyEnvelope, cluster, privacy, locator, err := validateEpochOneInputs(value)
	if err != nil {
		return err
	}
	trustFD, err := trustbootstrap.OpenOrCreateSystemTrustDirectory()
	if err != nil {
		return err
	}
	defer syscall.Close(trustFD)
	locatorDigest, err := trustbootstrap.InstallLocatorOnce(trustFD, locator)
	if err != nil {
		return err
	}
	if err := installDomain(
		trustFD, "cluster", value.clusterUUID, clusterEnvelope,
		trustbootstrap.AnchorCluster, cluster, locatorDigest,
	); err != nil {
		return err
	}
	if err := installDomain(
		trustFD, "privacy", value.privacyUUID, privacyEnvelope,
		trustbootstrap.AnchorPrivacy, privacy, locatorDigest,
	); err != nil {
		return err
	}
	_, err = fmt.Fprintln(output, `{"schema":"tetra.security.trust-provision-result.v1","status":"INSTALLED","locator_generation":1}`)
	return err
}

func runRotation(kindName, envelopePath string, output io.Writer) error {
	if kindName != "cluster" && kindName != "privacy" {
		return errors.New("rotation kind must be cluster or privacy")
	}
	maximum := int64(trustbootstrap.ClusterBootstrapMaximumBytes + 136)
	if kindName == "privacy" {
		maximum = trustbootstrap.PrivacyBootstrapMaximumBytes + 136
	}
	nextEnvelope, err := readBounded(envelopePath, maximum)
	if err != nil {
		return err
	}
	trustFD, err := trustbootstrap.OpenSystemTrustDirectory()
	if err != nil {
		return err
	}
	defer syscall.Close(trustFD)
	locator, locatorDigest, err := trustbootstrap.ReadInstalledLocator(trustFD)
	if err != nil {
		return err
	}
	kind := trustbootstrap.AnchorCluster
	domainUUID := locator.ClusterUUID
	if kindName == "privacy" {
		kind = trustbootstrap.AnchorPrivacy
		domainUUID = locator.PrivacyDomainUUID
	}
	uuid, err := trustbootstrap.FormatCanonicalUUID(domainUUID)
	if err != nil {
		return err
	}
	domainFD, err := trustbootstrap.OpenTrustDomainDirectory(trustFD, kindName, uuid)
	if err != nil {
		return err
	}
	defer syscall.Close(domainFD)
	currentState, currentEnvelope, err := trustbootstrap.ReadInstalledDomain(domainFD, kind)
	if err != nil {
		return err
	}
	if currentState.DomainBindingSHA256 != locatorDigest {
		return errors.New("anchor state locator binding mismatch")
	}
	var current, next trustbootstrap.ParsedBootstrap
	if kind == trustbootstrap.AnchorCluster {
		current, err = trustbootstrap.ParseAnchoredClusterBootstrap(currentEnvelope, currentState)
		if err == nil && bytes.Equal(currentEnvelope, nextEnvelope) {
			_, err = fmt.Fprintln(output, `{"schema":"tetra.security.trust-provision-result.v1","status":"UNCHANGED"}`)
			return err
		}
		if err == nil {
			next, err = trustbootstrap.ParseClusterBootstrapEnvelope(
				nextEnvelope, current.PublicKey, current.Epoch, current.JCSSHA256,
			)
		}
	} else {
		current, err = trustbootstrap.ParseAnchoredPrivacyBootstrap(currentEnvelope, currentState)
		if err == nil && bytes.Equal(currentEnvelope, nextEnvelope) {
			_, err = fmt.Fprintln(output, `{"schema":"tetra.security.trust-provision-result.v1","status":"UNCHANGED"}`)
			return err
		}
		if err == nil {
			next, err = trustbootstrap.ParsePrivacyBootstrapEnvelope(
				nextEnvelope, current.PublicKey, current.Epoch, current.JCSSHA256,
			)
		}
	}
	if err != nil {
		return err
	}
	if next.DomainUUID != domainUUID {
		return errors.New("rotation changes immutable trust domain UUID")
	}
	envelopeDigest := sha256.Sum256(nextEnvelope)
	if err := trustbootstrap.InstallBootstrapTransaction(domainFD, nextEnvelope, trustbootstrap.AnchorState{
		Kind: kind, SlotIndex: 1 - currentState.SlotIndex,
		StateGeneration: currentState.StateGeneration + 1,
		BootstrapEpoch:  next.Epoch, BootstrapJCSSHA256: next.JCSSHA256,
		BootstrapEnvelopeSHA256: envelopeDigest,
		PreviousJCSSHA256:       next.PreviousJCS,
		DomainBindingSHA256:     locatorDigest,
	}); err != nil {
		return err
	}
	_, err = fmt.Fprintln(output, `{"schema":"tetra.security.trust-provision-result.v1","status":"ROTATED"}`)
	return err
}

func validateEpochOneInputs(value options) (
	[]byte,
	[]byte,
	trustbootstrap.ParsedBootstrap,
	trustbootstrap.ParsedBootstrap,
	trustbootstrap.Locator,
	error,
) {
	var emptyParsed trustbootstrap.ParsedBootstrap
	var emptyLocator trustbootstrap.Locator
	if value.nodeID == 0 || uint64(value.nodeID) > uint64(^uint32(0)) {
		return nil, nil, emptyParsed, emptyParsed, emptyLocator, errors.New("node ID is outside nonzero u32")
	}
	clusterUUID, err := trustbootstrap.ParseCanonicalUUIDv4(value.clusterUUID)
	if err != nil {
		return nil, nil, emptyParsed, emptyParsed, emptyLocator, err
	}
	privacyUUID, err := trustbootstrap.ParseCanonicalUUIDv4(value.privacyUUID)
	if err != nil {
		return nil, nil, emptyParsed, emptyParsed, emptyLocator, err
	}
	deploymentUUID, err := trustbootstrap.ParseCanonicalUUIDv4(value.deploymentUUID)
	if err != nil {
		return nil, nil, emptyParsed, emptyParsed, emptyLocator, err
	}
	clusterEnvelope, err := readBounded(value.clusterEnvelope, trustbootstrap.ClusterBootstrapMaximumBytes+72)
	if err != nil {
		return nil, nil, emptyParsed, emptyParsed, emptyLocator, err
	}
	privacyEnvelope, err := readBounded(value.privacyEnvelope, trustbootstrap.PrivacyBootstrapMaximumBytes+72)
	if err != nil {
		return nil, nil, emptyParsed, emptyParsed, emptyLocator, err
	}
	cluster, err := trustbootstrap.ParseClusterBootstrapEnvelope(clusterEnvelope, nil, 0, [32]byte{})
	if err != nil {
		return nil, nil, emptyParsed, emptyParsed, emptyLocator, err
	}
	privacy, err := trustbootstrap.ParsePrivacyBootstrapEnvelope(privacyEnvelope, nil, 0, [32]byte{})
	if err != nil {
		return nil, nil, emptyParsed, emptyParsed, emptyLocator, err
	}
	if cluster.DomainUUID != clusterUUID || privacy.DomainUUID != privacyUUID {
		return nil, nil, emptyParsed, emptyParsed, emptyLocator, errors.New("bootstrap UUID differs from explicit locator UUID")
	}
	if err := trustbootstrap.ValidateDistinctKeyDomains([]trustbootstrap.KeyDomain{
		{Name: "cluster-offline", Public: cluster.PublicKey, KeyID: cluster.KeyID},
		{Name: "privacy-offline", Public: privacy.PublicKey, KeyID: privacy.KeyID},
	}); err != nil {
		return nil, nil, emptyParsed, emptyParsed, emptyLocator, err
	}
	locator := trustbootstrap.Locator{
		Generation: 1, ClusterUUID: clusterUUID, PrivacyDomainUUID: privacyUUID,
		DeploymentUUID: deploymentUUID, NodeID: uint32(value.nodeID),
		ClusterGenesisJCSSHA256: cluster.JCSSHA256,
		PrivacyGenesisJCSSHA256: privacy.JCSSHA256,
		ClusterOfflineRootKeyID: cluster.KeyID,
		PrivacyOfflineRootKeyID: privacy.KeyID,
	}
	return clusterEnvelope, privacyEnvelope, cluster, privacy, locator, nil
}

func installDomain(
	trustFD int,
	kindName, uuid string,
	envelope []byte,
	kind trustbootstrap.AnchorKind,
	bootstrap trustbootstrap.ParsedBootstrap,
	locatorDigest [32]byte,
) error {
	directoryFD, err := trustbootstrap.OpenOrCreateTrustDomainDirectory(trustFD, kindName, uuid)
	if err != nil {
		return err
	}
	defer syscall.Close(directoryFD)
	envelopeDigest := sha256.Sum256(envelope)
	return trustbootstrap.InstallBootstrapTransaction(directoryFD, envelope, trustbootstrap.AnchorState{
		Kind: kind, SlotIndex: 0, StateGeneration: 1, BootstrapEpoch: bootstrap.Epoch,
		BootstrapJCSSHA256:      bootstrap.JCSSHA256,
		BootstrapEnvelopeSHA256: envelopeDigest,
		PreviousJCSSHA256:       bootstrap.PreviousJCS,
		DomainBindingSHA256:     locatorDigest,
	})
}

func readBounded(path string, maximum int64) ([]byte, error) {
	if path == "" {
		return nil, errors.New("bootstrap envelope path is required")
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	stat, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if !stat.Mode().IsRegular() || stat.Size() <= 0 || stat.Size() > maximum {
		return nil, errors.New("bootstrap envelope file violates byte/type bound")
	}
	raw, err := io.ReadAll(io.LimitReader(file, maximum+1))
	if err != nil {
		return nil, err
	}
	if int64(len(raw)) != stat.Size() {
		return nil, errors.New("bootstrap envelope changed while reading")
	}
	return raw, nil
}

// Main runs this tool with the selected command arguments.
func Main() { main() }
