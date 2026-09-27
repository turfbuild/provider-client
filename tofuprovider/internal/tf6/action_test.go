package tf6_test

import (
	"io"
	"testing"

	"github.com/zclconf/go-cty/cty"
	gomock "go.uber.org/mock/gomock"
	grpc "google.golang.org/grpc"

	"github.com/opentofu/provider-client/tofuprovider/grpc/tfplugin6"
	"github.com/opentofu/provider-client/tofuprovider/internal/mockutil"
	"github.com/opentofu/provider-client/tofuprovider/internal/tf6"
	"github.com/opentofu/provider-client/tofuprovider/providerops"
	"github.com/opentofu/provider-client/tofuprovider/providerschema"
)

// fakeInvokeActionStream is a minimal grpc.ServerStreamingClient that yields a
// fixed sequence of events and then io.EOF. The wrapper only calls Recv; the
// embedded nil ClientStream satisfies the rest of the interface.
type fakeInvokeActionStream struct {
	grpc.ClientStream
	events []*tfplugin6.InvokeAction_Event
	pos    int
}

func (s *fakeInvokeActionStream) Recv() (*tfplugin6.InvokeAction_Event, error) {
	if s.pos >= len(s.events) {
		return nil, io.EOF
	}
	ev := s.events[s.pos]
	s.pos++
	return ev, nil
}

func progressEvent(msg string) *tfplugin6.InvokeAction_Event {
	return &tfplugin6.InvokeAction_Event{
		Type: &tfplugin6.InvokeAction_Event_Progress_{
			Progress: &tfplugin6.InvokeAction_Event_Progress{Message: msg},
		},
	}
}

func completedEvent(diags ...*tfplugin6.Diagnostic) *tfplugin6.InvokeAction_Event {
	return &tfplugin6.InvokeAction_Event{
		Type: &tfplugin6.InvokeAction_Event_Completed_{
			Completed: &tfplugin6.InvokeAction_Event_Completed{Diagnostics: diags},
		},
	}
}

func TestInvokeAction(t *testing.T) {
	testProviderCalls(t,
		map[string]providerCallTest[*providerops.InvokeActionRequest, providerops.InvokeActionResponse]{
			"progress then completed": {
				Mock: func(expect *MockProviderClientMockRecorder) {
					expect.InvokeAction(
						mockutil.AnyContext(),
						mockutil.Eq(&tfplugin6.InvokeAction_Request{
							ActionType: "do_action",
							Config:     &tfplugin6.DynamicValue{Msgpack: mockutil.MsgPack("cfg")},
						}),
					).Return(
						&fakeInvokeActionStream{events: []*tfplugin6.InvokeAction_Event{
							progressEvent("step 1"),
							progressEvent("step 2"),
							completedEvent(),
						}}, nil,
					)
				},
				Request: &providerops.InvokeActionRequest{
					ActionType: "do_action",
					Config:     providerschema.NewDynamicValue(cty.StringVal("cfg"), cty.String),
				},
				Check: func(t *testing.T, resp providerops.InvokeActionResponse) {
					var progresses []string
					completedSeen := false
					for {
						ev, err := resp.Recv()
						if err == io.EOF {
							break
						}
						if err != nil {
							t.Fatalf("unexpected Recv error: %s", err)
						}
						if msg, ok := ev.Progress(); ok {
							progresses = append(progresses, msg)
							continue
						}
						if diags, ok := ev.Completed(); ok {
							completedSeen = true
							if diags.HasErrors() {
								t.Errorf("unexpected error diagnostics in completion")
							}
							continue
						}
						t.Errorf("event is neither progress nor completed")
					}
					if want := []string{"step 1", "step 2"}; len(progresses) != len(want) ||
						progresses[0] != want[0] || progresses[1] != want[1] {
						t.Errorf("wrong progress messages\ngot:  %v\nwant: %v", progresses, want)
					}
					if !completedSeen {
						t.Errorf("never saw completion event")
					}
				},
			},
		},
		func(t *testing.T, provider *tf6.Provider, req *providerops.InvokeActionRequest) (providerops.InvokeActionResponse, error) {
			return provider.InvokeAction(t.Context(), req)
		},
	)
}

// TestInvokeActionClientCapabilities pins that the caller's capabilities ride
// the invoke request: a provider that deferred at plan time under
// deferral_allowed must see the same client at invoke time.
func TestInvokeActionClientCapabilities(t *testing.T) {
	testProviderCalls(t,
		map[string]providerCallTest[*providerops.InvokeActionRequest, providerops.InvokeActionResponse]{
			"capabilities sent": {
				Mock: func(expect *MockProviderClientMockRecorder) {
					expect.InvokeAction(
						mockutil.AnyContext(),
						mockutil.Eq(&tfplugin6.InvokeAction_Request{
							ActionType:         "do_action",
							Config:             &tfplugin6.DynamicValue{Msgpack: mockutil.MsgPack("cfg")},
							ClientCapabilities: &tfplugin6.ClientCapabilities{DeferralAllowed: true},
						}),
					).Return(
						&fakeInvokeActionStream{events: []*tfplugin6.InvokeAction_Event{completedEvent()}}, nil,
					)
				},
				Request: &providerops.InvokeActionRequest{
					ActionType:         "do_action",
					Config:             providerschema.NewDynamicValue(cty.StringVal("cfg"), cty.String),
					ClientCapabilities: &providerops.ClientCapabilities{SupportsDeferral: true},
				},
			},
		},
		func(t *testing.T, provider *tf6.Provider, req *providerops.InvokeActionRequest) (providerops.InvokeActionResponse, error) {
			return provider.InvokeAction(t.Context(), req)
		},
	)
}

func TestValidateActionConfig(t *testing.T) {
	testProviderCalls(t,
		map[string]providerCallTest[*providerops.ValidateActionConfigRequest, providerops.ValidateActionConfigResponse]{
			"clean": {
				Mock: func(expect *MockProviderClientMockRecorder) {
					expect.ValidateActionConfig(
						mockutil.AnyContext(),
						mockutil.Eq(&tfplugin6.ValidateActionConfig_Request{
							ActionType: "do_action",
							Config:     &tfplugin6.DynamicValue{Msgpack: mockutil.MsgPack("cfg")},
						}),
					).Return(&tfplugin6.ValidateActionConfig_Response{}, nil)
				},
				Request: &providerops.ValidateActionConfigRequest{
					ActionType: "do_action",
					Config:     providerschema.NewDynamicValue(cty.StringVal("cfg"), cty.String),
				},
				Check: func(t *testing.T, resp providerops.ValidateActionConfigResponse) {
					mockutil.AssertNoDiags(t, resp.Diagnostics())
				},
			},
			"diagnostics": {
				Mock: func(expect *MockProviderClientMockRecorder) {
					expect.ValidateActionConfig(mockutil.AnyContext(), gomock.Any()).Return(
						&tfplugin6.ValidateActionConfig_Response{
							Diagnostics: []*tfplugin6.Diagnostic{{
								Severity: tfplugin6.Diagnostic_ERROR,
								Summary:  "Invalid action configuration",
								Detail:   "The provider disagrees.",
							}},
						}, nil)
				},
				Request: &providerops.ValidateActionConfigRequest{
					ActionType: "do_action",
					Config:     providerschema.NewDynamicValue(cty.StringVal("cfg"), cty.String),
				},
				Check: func(t *testing.T, resp providerops.ValidateActionConfigResponse) {
					if !resp.Diagnostics().HasErrors() {
						t.Error("expected error diagnostics")
					}
				},
			},
		},
		func(t *testing.T, provider *tf6.Provider, req *providerops.ValidateActionConfigRequest) (providerops.ValidateActionConfigResponse, error) {
			return provider.ValidateActionConfig(t.Context(), req)
		},
	)
}

func TestPlanAction(t *testing.T) {
	testProviderCalls(t,
		map[string]providerCallTest[*providerops.PlanActionRequest, providerops.PlanActionResponse]{
			"invocable": {
				Mock: func(expect *MockProviderClientMockRecorder) {
					expect.PlanAction(
						mockutil.AnyContext(),
						mockutil.Eq(&tfplugin6.PlanAction_Request{
							ActionType:         "do_action",
							Config:             &tfplugin6.DynamicValue{Msgpack: mockutil.MsgPack("cfg")},
							ClientCapabilities: &tfplugin6.ClientCapabilities{DeferralAllowed: true},
						}),
					).Return(&tfplugin6.PlanAction_Response{}, nil)
				},
				Request: &providerops.PlanActionRequest{
					ActionType:         "do_action",
					Config:             providerschema.NewDynamicValue(cty.StringVal("cfg"), cty.String),
					ClientCapabilities: &providerops.ClientCapabilities{SupportsDeferral: true},
				},
				Check: func(t *testing.T, resp providerops.PlanActionResponse) {
					mockutil.AssertNoDiags(t, resp.Diagnostics())
					if resp.Deferred() != nil {
						t.Errorf("unexpected deferral: %v", resp.Deferred().Reason())
					}
				},
			},
			"deferred": {
				Mock: func(expect *MockProviderClientMockRecorder) {
					expect.PlanAction(mockutil.AnyContext(), gomock.Any()).Return(
						&tfplugin6.PlanAction_Response{
							Deferred: &tfplugin6.Deferred{Reason: tfplugin6.Deferred_PROVIDER_CONFIG_UNKNOWN},
						}, nil)
				},
				Request: &providerops.PlanActionRequest{
					ActionType:         "do_action",
					Config:             providerschema.NewDynamicValue(cty.StringVal("cfg"), cty.String),
					ClientCapabilities: &providerops.ClientCapabilities{SupportsDeferral: true},
				},
				Check: func(t *testing.T, resp providerops.PlanActionResponse) {
					mockutil.AssertNoDiags(t, resp.Diagnostics())
					def := resp.Deferred()
					if def == nil {
						t.Fatal("expected a deferral")
					}
					if got, want := def.Reason(), providerops.DeferredBecauseProviderConfigUnknown; got != want {
						t.Errorf("wrong deferral reason\ngot:  %v\nwant: %v", got, want)
					}
				},
			},
			"diagnostics": {
				Mock: func(expect *MockProviderClientMockRecorder) {
					expect.PlanAction(mockutil.AnyContext(), gomock.Any()).Return(
						&tfplugin6.PlanAction_Response{
							Diagnostics: []*tfplugin6.Diagnostic{{
								Severity: tfplugin6.Diagnostic_ERROR,
								Summary:  "Cannot plan action",
								Detail:   "The provider disagrees.",
							}},
						}, nil)
				},
				Request: &providerops.PlanActionRequest{
					ActionType: "do_action",
					Config:     providerschema.NewDynamicValue(cty.StringVal("cfg"), cty.String),
				},
				Check: func(t *testing.T, resp providerops.PlanActionResponse) {
					if !resp.Diagnostics().HasErrors() {
						t.Error("expected error diagnostics")
					}
				},
			},
		},
		func(t *testing.T, provider *tf6.Provider, req *providerops.PlanActionRequest) (providerops.PlanActionResponse, error) {
			return provider.PlanAction(t.Context(), req)
		},
	)
}
