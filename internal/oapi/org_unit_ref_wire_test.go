package oapi_test

import (
	"encoding/json"

	"github.com/google/uuid"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"go.emeland.io/modelsrv/internal/oapi"
	"go.emeland.io/modelsrv/pkg/events"
	"go.emeland.io/modelsrv/pkg/model"
	"go.emeland.io/modelsrv/pkg/model/iam"
)

var _ = Describe("OrgUnit refs on the wire", func() {
	var m model.Model

	BeforeEach(func() {
		var err error
		m, err = model.NewModel(events.NewListSink())
		Expect(err).NotTo(HaveOccurred())
	})

	Describe("Identity", func() {
		It("round-trips the org unit id through the DTO and JSON", func() {
			ou := iam.NewOrgUnit(uuid.New())
			ou.SetDisplayName("platform")
			Expect(m.AddOrgUnit(ou)).To(Succeed())
			ghost := uuid.New() // not (yet) known to the model

			known := iam.NewIdentity(uuid.New())
			known.SetDisplayName("alice")
			known.SetOrgUnit(&iam.OrgUnitRef{OrgUnit: ou, OrgUnitId: ou.GetOrgUnitId()})

			raw, err := json.Marshal(oapi.IdentityToDto(known))
			Expect(err).NotTo(HaveOccurred())
			Expect(string(raw)).To(ContainSubstring(ou.GetOrgUnitId().String()))

			var dto oapi.Identity
			Expect(json.Unmarshal(raw, &dto)).To(Succeed())
			back, err := oapi.IdentityFromDto(m, &dto)
			Expect(err).NotTo(HaveOccurred())
			Expect(back.GetOrgUnit()).NotTo(BeNil())
			Expect(back.GetOrgUnit().EffectiveParentOrgUnitID()).To(Equal(ou.GetOrgUnitId()))
			Expect(back.GetOrgUnit().ResolvedOrgUnit()).NotTo(BeNil(), "known org units are resolved")

			unknown := iam.NewIdentity(uuid.New())
			unknown.SetDisplayName("bob")
			unknown.SetOrgUnit(&iam.OrgUnitRef{OrgUnitId: ghost})

			raw, err = json.Marshal(oapi.IdentityToDto(unknown))
			Expect(err).NotTo(HaveOccurred())
			Expect(string(raw)).To(ContainSubstring(ghost.String()))

			Expect(json.Unmarshal(raw, &dto)).To(Succeed())
			back, err = oapi.IdentityFromDto(m, &dto)
			Expect(err).NotTo(HaveOccurred())
			Expect(back.GetOrgUnit()).NotTo(BeNil())
			Expect(back.GetOrgUnit().EffectiveParentOrgUnitID()).To(Equal(ghost))
			Expect(back.GetOrgUnit().ResolvedOrgUnit()).To(BeNil(), "unknown org units stay as plain ids")
		})

		It("keeps the org unit through a replication event", func() {
			ouID := uuid.New()
			id := iam.NewIdentity(uuid.New())
			id.SetDisplayName("alice")
			id.SetOrgUnit(&iam.OrgUnitRef{OrgUnitId: ouID})

			wire, err := oapi.PushWireEventFromDomain(&events.Event{
				ResourceType: events.IdentityResource,
				Operation:    events.CreateOperation,
				ResourceId:   id.GetIdentityId(),
				Objects:      []any{id},
			})
			Expect(err).NotTo(HaveOccurred())
			Expect(wire.Resource).NotTo(BeNil())
			Expect((*wire.Resource)["orgUnit"]).To(Equal(ouID.String()))

			back, err := oapi.ReplicationEventFromWire(m, &wire)
			Expect(err).NotTo(HaveOccurred())
			got, ok := back.Objects[0].(iam.Identity)
			Expect(ok).To(BeTrue())
			Expect(got.GetOrgUnit()).NotTo(BeNil())
			Expect(got.GetOrgUnit().EffectiveParentOrgUnitID()).To(Equal(ouID))
		})

		It("omits the orgUnit field for an identity without an org unit", func() {
			id := iam.NewIdentity(uuid.New())
			id.SetDisplayName("alice")

			raw, err := json.Marshal(oapi.IdentityToDto(id))
			Expect(err).NotTo(HaveOccurred())
			Expect(string(raw)).NotTo(ContainSubstring("orgUnit"))

			var dto oapi.Identity
			Expect(json.Unmarshal(raw, &dto)).To(Succeed())
			back, err := oapi.IdentityFromDto(m, &dto)
			Expect(err).NotTo(HaveOccurred())
			Expect(back.GetOrgUnit()).To(BeNil())
		})

		It("decodes an identity without orgUnit from an older peer", func() {
			res := map[string]interface{}{
				"identityId":  uuid.New().String(),
				"displayName": "bob",
				"annotations": []interface{}{},
			}
			ev := oapi.Event{Kind: "Identity", Operation: "Create", Resource: &res}
			out, err := oapi.ReplicationEventFromWire(m, &ev)
			Expect(err).NotTo(HaveOccurred())
			Expect(out.Objects[0].(iam.Identity).GetOrgUnit()).To(BeNil())
		})

		It("coalesces a domain-shaped OrgUnit object into orgUnit", func() {
			ouID := uuid.New()
			res := map[string]interface{}{
				"identityId":  uuid.New().String(),
				"displayName": "alice",
				"OrgUnit":     map[string]interface{}{"OrgUnitId": ouID.String()},
				"annotations": []interface{}{},
			}
			ev := oapi.Event{Kind: "Identity", Operation: "Create", Resource: &res}
			out, err := oapi.ReplicationEventFromWire(m, &ev)
			Expect(err).NotTo(HaveOccurred())
			got := out.Objects[0].(iam.Identity)
			Expect(got.GetOrgUnit()).NotTo(BeNil())
			Expect(got.GetOrgUnit().EffectiveParentOrgUnitID()).To(Equal(ouID))
			Expect(got.GetOrgUnit().ResolvedOrgUnit()).To(BeNil())
		})
	})

	Describe("Group", func() {
		It("round-trips the org unit id through the DTO and JSON", func() {
			ou := iam.NewOrgUnit(uuid.New())
			ou.SetDisplayName("platform")
			Expect(m.AddOrgUnit(ou)).To(Succeed())
			ghost := uuid.New()

			known := iam.NewGroup(uuid.New())
			known.SetDisplayName("admins")
			known.SetOrgUnit(&iam.OrgUnitRef{OrgUnit: ou, OrgUnitId: ou.GetOrgUnitId()})

			raw, err := json.Marshal(oapi.GroupToDto(known))
			Expect(err).NotTo(HaveOccurred())
			Expect(string(raw)).To(ContainSubstring(ou.GetOrgUnitId().String()))

			var dto oapi.Group
			Expect(json.Unmarshal(raw, &dto)).To(Succeed())
			back, err := oapi.GroupFromDto(m, &dto)
			Expect(err).NotTo(HaveOccurred())
			Expect(back.GetOrgUnit()).NotTo(BeNil())
			Expect(back.GetOrgUnit().EffectiveParentOrgUnitID()).To(Equal(ou.GetOrgUnitId()))
			Expect(back.GetOrgUnit().ResolvedOrgUnit()).NotTo(BeNil(), "known org units are resolved")

			unknown := iam.NewGroup(uuid.New())
			unknown.SetDisplayName("guests")
			unknown.SetOrgUnit(&iam.OrgUnitRef{OrgUnitId: ghost})

			raw, err = json.Marshal(oapi.GroupToDto(unknown))
			Expect(err).NotTo(HaveOccurred())
			Expect(string(raw)).To(ContainSubstring(ghost.String()))

			Expect(json.Unmarshal(raw, &dto)).To(Succeed())
			back, err = oapi.GroupFromDto(m, &dto)
			Expect(err).NotTo(HaveOccurred())
			Expect(back.GetOrgUnit()).NotTo(BeNil())
			Expect(back.GetOrgUnit().EffectiveParentOrgUnitID()).To(Equal(ghost))
			Expect(back.GetOrgUnit().ResolvedOrgUnit()).To(BeNil(), "unknown org units stay as plain ids")
		})

		It("keeps the org unit through a replication event", func() {
			ouID := uuid.New()
			g := iam.NewGroup(uuid.New())
			g.SetDisplayName("admins")
			g.SetOrgUnit(&iam.OrgUnitRef{OrgUnitId: ouID})

			wire, err := oapi.PushWireEventFromDomain(&events.Event{
				ResourceType: events.GroupResource,
				Operation:    events.CreateOperation,
				ResourceId:   g.GetGroupId(),
				Objects:      []any{g},
			})
			Expect(err).NotTo(HaveOccurred())
			Expect(wire.Resource).NotTo(BeNil())
			Expect((*wire.Resource)["orgUnit"]).To(Equal(ouID.String()))

			back, err := oapi.ReplicationEventFromWire(m, &wire)
			Expect(err).NotTo(HaveOccurred())
			got, ok := back.Objects[0].(iam.Group)
			Expect(ok).To(BeTrue())
			Expect(got.GetOrgUnit()).NotTo(BeNil())
			Expect(got.GetOrgUnit().EffectiveParentOrgUnitID()).To(Equal(ouID))
		})

		It("omits the orgUnit field for a group without an org unit", func() {
			g := iam.NewGroup(uuid.New())
			g.SetDisplayName("empty")

			raw, err := json.Marshal(oapi.GroupToDto(g))
			Expect(err).NotTo(HaveOccurred())
			Expect(string(raw)).NotTo(ContainSubstring("orgUnit"))

			var dto oapi.Group
			Expect(json.Unmarshal(raw, &dto)).To(Succeed())
			back, err := oapi.GroupFromDto(m, &dto)
			Expect(err).NotTo(HaveOccurred())
			Expect(back.GetOrgUnit()).To(BeNil())
		})

		It("keeps the org unit and members through the same replication event", func() {
			ouID, memberID := uuid.New(), uuid.New()
			g := iam.NewGroup(uuid.New())
			g.SetDisplayName("billing")
			g.SetOrgUnit(&iam.OrgUnitRef{OrgUnitId: ouID})
			g.SetMembers([]*iam.IdentityRef{{IdentityId: memberID}})

			wire, err := oapi.PushWireEventFromDomain(&events.Event{
				ResourceType: events.GroupResource,
				Operation:    events.CreateOperation,
				ResourceId:   g.GetGroupId(),
				Objects:      []any{g},
			})
			Expect(err).NotTo(HaveOccurred())
			Expect((*wire.Resource)["orgUnit"]).To(Equal(ouID.String()))

			back, err := oapi.ReplicationEventFromWire(m, &wire)
			Expect(err).NotTo(HaveOccurred())
			got := back.Objects[0].(iam.Group)
			Expect(got.GetOrgUnit().EffectiveParentOrgUnitID()).To(Equal(ouID))
			Expect(got.GetMembers()).To(HaveLen(1))
			Expect(got.GetMembers()[0].EffectiveIdentityID()).To(Equal(memberID))
		})

		It("coalesces a domain-shaped OrgUnit object into orgUnit", func() {
			ouID := uuid.New()
			res := map[string]interface{}{
				"groupId":     uuid.New().String(),
				"displayName": "admins",
				"OrgUnit":     map[string]interface{}{"OrgUnitId": ouID.String()},
				"annotations": []interface{}{},
			}
			ev := oapi.Event{Kind: "Group", Operation: "Create", Resource: &res}
			out, err := oapi.ReplicationEventFromWire(m, &ev)
			Expect(err).NotTo(HaveOccurred())
			Expect(out.Objects[0].(iam.Group).GetOrgUnit().EffectiveParentOrgUnitID()).To(Equal(ouID))
		})
	})

	Describe("OrgUnit parent", func() {
		It("round-trips the parent id through the DTO and JSON", func() {
			parent := iam.NewOrgUnit(uuid.New())
			parent.SetDisplayName("root")
			Expect(m.AddOrgUnit(parent)).To(Succeed())
			ghost := uuid.New()

			known := iam.NewOrgUnit(uuid.New())
			known.SetDisplayName("child")
			known.SetParentByRef(parent)

			raw, err := json.Marshal(oapi.OrgUnitToDto(known))
			Expect(err).NotTo(HaveOccurred())
			Expect(string(raw)).To(ContainSubstring(parent.GetOrgUnitId().String()))

			var dto oapi.OrgUnit
			Expect(json.Unmarshal(raw, &dto)).To(Succeed())
			back, err := oapi.OrgUnitFromDto(m, &dto)
			Expect(err).NotTo(HaveOccurred())
			Expect(back.GetParentId()).To(Equal(parent.GetOrgUnitId()))
			resolved, err := back.GetParent()
			Expect(err).NotTo(HaveOccurred())
			Expect(resolved).NotTo(BeNil(), "known parents are resolved")

			unknown := iam.NewOrgUnit(uuid.New())
			unknown.SetDisplayName("orphan")
			unknown.SetParentById(ghost)

			raw, err = json.Marshal(oapi.OrgUnitToDto(unknown))
			Expect(err).NotTo(HaveOccurred())
			Expect(string(raw)).To(ContainSubstring(ghost.String()))

			Expect(json.Unmarshal(raw, &dto)).To(Succeed())
			back, err = oapi.OrgUnitFromDto(m, &dto)
			Expect(err).NotTo(HaveOccurred())
			Expect(back.GetParentId()).To(Equal(ghost))
			resolved, err = back.GetParent()
			Expect(err).NotTo(HaveOccurred())
			Expect(resolved).To(BeNil(), "unknown parents stay as plain ids")
		})

		It("keeps the parent through a replication event", func() {
			parentID := uuid.New()
			ou := iam.NewOrgUnit(uuid.New())
			ou.SetDisplayName("child")
			ou.SetParentById(parentID)

			wire, err := oapi.PushWireEventFromDomain(&events.Event{
				ResourceType: events.OrgUnitResource,
				Operation:    events.CreateOperation,
				ResourceId:   ou.GetOrgUnitId(),
				Objects:      []any{ou},
			})
			Expect(err).NotTo(HaveOccurred())
			Expect((*wire.Resource)["parent"]).To(Equal(parentID.String()))

			back, err := oapi.ReplicationEventFromWire(m, &wire)
			Expect(err).NotTo(HaveOccurred())
			got := back.Objects[0].(iam.OrgUnit)
			Expect(got.GetParentId()).To(Equal(parentID))
		})

		It("omits the parent field for a top-level org unit", func() {
			ou := iam.NewOrgUnit(uuid.New())
			ou.SetDisplayName("root")

			raw, err := json.Marshal(oapi.OrgUnitToDto(ou))
			Expect(err).NotTo(HaveOccurred())
			Expect(string(raw)).NotTo(ContainSubstring("parent"))

			var dto oapi.OrgUnit
			Expect(json.Unmarshal(raw, &dto)).To(Succeed())
			back, err := oapi.OrgUnitFromDto(m, &dto)
			Expect(err).NotTo(HaveOccurred())
			Expect(back.GetParentId()).To(Equal(uuid.Nil))
		})

		It("decodes an org unit without parent from an older peer", func() {
			res := map[string]interface{}{
				"orgUnitId":   uuid.New().String(),
				"displayName": "root",
				"annotations": []interface{}{},
			}
			ev := oapi.Event{Kind: "OrgUnit", Operation: "Create", Resource: &res}
			out, err := oapi.ReplicationEventFromWire(m, &ev)
			Expect(err).NotTo(HaveOccurred())
			Expect(out.Objects[0].(iam.OrgUnit).GetParentId()).To(Equal(uuid.Nil))
		})

		It("coalesces a domain-shaped Parent object into parent", func() {
			parentID := uuid.New()
			res := map[string]interface{}{
				"orgUnitId":   uuid.New().String(),
				"displayName": "child",
				"Parent":      map[string]interface{}{"OrgUnitId": parentID.String()},
				"annotations": []interface{}{},
			}
			ev := oapi.Event{Kind: "OrgUnit", Operation: "Create", Resource: &res}
			out, err := oapi.ReplicationEventFromWire(m, &ev)
			Expect(err).NotTo(HaveOccurred())
			Expect(out.Objects[0].(iam.OrgUnit).GetParentId()).To(Equal(parentID))
		})
	})
})
