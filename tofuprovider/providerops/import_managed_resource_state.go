package providerops

import (
	"iter"

	"github.com/opentofu/provider-client/tofuprovider/internal/common"
	"github.com/opentofu/provider-client/tofuprovider/providerschema"
)

type ImportManagedResourceStateRequest struct {
	// ResourceType is the name of the type of resource the object should
	// be imported as.
	ResourceType string

	// ID is some sort of unique identifier for the object to be imported,
	// in a format decided by the provider.
	ID string

	// ClientCapabilities allows the caller to declare that it is capable of
	// handling certain response data that was added to the protocol after
	// it was initially defined, and thus which the provider must disable
	// by default to avoid confusing older clients.
	ClientCapabilities *ClientCapabilities

	// Identity locates the object to be imported by its resource identity,
	// as an alternative to the string ID.
	//
	// Callers set either ID or Identity, not both. Identity-keyed import
	// requires the resource type to declare an identity schema; the value must
	// conform to it and must populate at least every attribute whose
	// [providerschema.IdentityAttribute.ImportUsage] is
	// [providerschema.AttributeRequired]. Leave unassigned
	// ([providerschema.NoDynamicValue]) to import by ID.
	Identity providerschema.DynamicValueIn
}

type ImportManagedResourceStateResponse interface {
	// Diagnostics are any diagnostics included in the provider's response.
	//
	// If the result's [Diagnostics.HasErrors] method returns true then
	// the results of all other methods are unspecified and meaningless.
	Diagnostics() Diagnostics

	// ImportedResources returns an interable sequence of the managed resource
	// objects that were imported.
	//
	// Although ImportManagedResourceState specifies just a single object
	// to import, providers are allowed to propose importing a number of
	// separate objects. It's never been very well defined when providers
	// ought to do this and what it means when they do, so different providers
	// use this ability in different ways. Some clients might prefer to
	// filter the result to include only objects whose resource type matches
	// the request, and possibly to fail if there isn't exactly one left
	// after that filtering, to approximate the effect of importing only
	// one specific object.
	ImportedResources() iter.Seq[ImportedManagedResource]

	// Deferred is non-nil if the provider has deferred the import in
	// response to the caller setting [ClientCapabilities.SupportsDeferral].
	// When non-nil, the imported state is a placeholder and callers must
	// not treat it as an authoritative description of the imported object.
	Deferred() Deferred

	common.Sealed
}

type ImportedManagedResource interface {
	ResourceType() string

	// Refer to [ApplyManagedResourceChangeResponse.NewState] for details on
	// how to use this.
	State() providerschema.DynamicValueOut

	// Refer to [ApplyManagedResourceChangeResponse.ProviderInternal] for
	// details on how to use this.
	ProviderInternal() []byte

	// Identity is the resource identity of the imported object, to be saved
	// alongside its state.
	//
	// Returns nil when the provider did not include identity in its response.
	Identity() providerschema.DynamicValueOut

	common.Sealed
}
