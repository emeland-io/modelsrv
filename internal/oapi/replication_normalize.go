package oapi

import "go.emeland.io/modelsrv/pkg/events"

// normalizeReplicationWireMap mutates wire so JSON matches OpenAPI shapes after encoding/json was
// applied to domain structs (which emit nested ref objects instead of plain UUID fields).
func normalizeReplicationWireMap(rt events.ResourceType, wire map[string]interface{}) {
	stripInvalidAnnotationsForOpenAPI(wire)
	switch rt {
	case events.SystemResource:
		coalesceRefSourcesToOpenAPIField(wire,
			[]string{"Parent", "parent"},
			"parent", "SystemId", "systemId")

	case events.SystemInstanceResource:
		// Do NOT map systemInstanceId here — that is this resource's own ID field.
		coalesceRefSourcesToOpenAPIField(wire,
			[]string{"System", "system", "systemId"},
			"system", "SystemId", "systemId")
		coalesceRefSourcesToOpenAPIField(wire,
			[]string{"Context", "context", "contextId"},
			"context", "ContextId", "contextId")

	case events.APIResource:
		coalesceRefSourcesToOpenAPIField(wire,
			[]string{"System", "system", "systemId"},
			"system", "SystemId", "systemId")

	case events.APIInstanceResource:
		coalesceRefSourcesToOpenAPIField(wire,
			[]string{"Api", "api", "apiId"},
			"api", "ApiID", "ApiId", "apiId")
		coalesceRefSourcesToOpenAPIField(wire,
			[]string{"SystemInstance", "systemInstance", "systemInstanceId"},
			"systemInstance", "InstanceId", "instanceId", "systemInstanceId")

	case events.ComponentResource:
		coalesceRefSourcesToOpenAPIField(wire,
			[]string{"System", "system", "systemId"},
			"system", "SystemId", "systemId")

	case events.ComponentInstanceResource:
		// systemInstanceId is the parent SystemInstance ref (OpenAPI field systemInstance).
		// The instance's own ID stays componentInstanceId — no conflict.
		coalesceRefSourcesToOpenAPIField(wire,
			[]string{"Component", "component", "componentId"},
			"component", "ComponentId", "componentId")
		coalesceRefSourcesToOpenAPIField(wire,
			[]string{"SystemInstance", "systemInstance", "systemInstanceId"},
			"systemInstance", "InstanceId", "instanceId", "systemInstanceId")

	case events.ContextResource:
		coalesceRefSourcesToOpenAPIField(wire, []string{"TypeRef", "Type", "type"}, "type", "ContextTypeId", "contextTypeId")
		coalesceRefSourcesToOpenAPIField(wire, []string{"Parent", "parent"}, "parent", "ContextId", "contextId")

	case events.NodeResource:
		coalesceRefSourcesToOpenAPIField(wire, []string{"TypeRef", "NodeType", "nodeType"}, "nodeType", "NodeTypeId", "nodeTypeId")

	case events.ProductResource:
		coalesceRefSourcesToOpenAPIField(wire, []string{"Vendor", "vendor"}, "vendor", "OrgUnitId", "orgUnitId")

	case events.FindingResource:
		coalesceRefSourcesToOpenAPIField(wire, []string{"TypeRef", "Type", "type"}, "type", "FindingTypeId", "findingTypeId")

	case events.OrgUnitResource:
		coalesceRefSourcesToOpenAPIField(wire, []string{"Parent", "parent"}, "parent", "OrgUnitId", "orgUnitId")

	case events.IdentityResource:
		coalesceRefSourcesToOpenAPIField(wire, []string{"OrgUnit", "orgUnit"}, "orgUnit", "OrgUnitId", "orgUnitId")

	case events.GroupResource:
		coalesceRefSourcesToOpenAPIField(wire, []string{"OrgUnit", "orgUnit"}, "orgUnit", "OrgUnitId", "orgUnitId")

	case events.PermissionResource:
		coalesceRefSourcesToOpenAPIField(wire, []string{"Spec", "spec"}, "spec", "PermissionSpecId", "permissionSpecId")

	case events.RoleResource:
		coalesceRefSourcesToOpenAPIField(wire, []string{"Spec", "spec"}, "spec", "RoleSpecId", "roleSpecId")
		// Domain field is "ContextRef" (not "Context"), so coalesceObjectToUUIDScalar would strand the
		// UUID at wire["ContextRef"] which does not case-insensitively match json:"context". Use
		// coalesceRefSourcesToOpenAPIField to explicitly write the target key "context".
		coalesceRefSourcesToOpenAPIField(wire, []string{"ContextRef", "context"}, "context", "ContextId", "contextId")
		// Domain serializes "Permissions" (capital); also handle the lowercase variant from
		// OpenAPI-shaped payloads.
		flattenRefObjectArrayToUUIDScalars(wire, "Permissions",
			"PermissionId", "permissionId")
		flattenRefObjectArrayToUUIDScalars(wire, "permissions",
			"PermissionId", "permissionId")

	case events.RoleSpecResource:
		// Domain serializes "Permissions" (capital); also handle the lowercase variant.
		flattenRefObjectArrayToUUIDScalars(wire, "Permissions",
			"PermissionSpecId", "permissionSpecId")
		flattenRefObjectArrayToUUIDScalars(wire, "permissions",
			"PermissionSpecId", "permissionSpecId")

	case events.BindingResource:
		coalesceObjectToUUIDScalar(wire, "Role", "role", "RoleId", "roleId")
		normalizeBindingSubjectWire(wire)
	}
}

// coalesceRefSourcesToOpenAPIField sets wire[openAPIJSONKey] from the first non-nil source key.
// Values may be bare UUID scalars (from OpenAPI-shaped payloads) or nested ref objects whose id
// appears under one of idKeys (domain TypeRef / Parent shapes from encoding/json).
func coalesceRefSourcesToOpenAPIField(wire map[string]interface{}, sourceKeys []string, openAPIJSONKey string, idKeys ...string) {
	for _, sk := range sourceKeys {
		if sk == "" {
			continue
		}
		v, ok := wire[sk]
		if !ok || v == nil {
			continue
		}
		switch t := v.(type) {
		case string:
			wire[openAPIJSONKey] = t
			deleteConflictingRefSourceKeys(wire, sourceKeys, openAPIJSONKey)
			return
		case float64:
			wire[openAPIJSONKey] = t
			deleteConflictingRefSourceKeys(wire, sourceKeys, openAPIJSONKey)
			return
		case map[string]interface{}:
			for _, ik := range idKeys {
				if x, ok := t[ik]; ok && x != nil {
					wire[openAPIJSONKey] = x
					deleteConflictingRefSourceKeys(wire, sourceKeys, openAPIJSONKey)
					return
				}
			}
		default:
			// Unexpected shape; try next source key.
		}
	}
}

// deleteConflictingRefSourceKeys removes domain / alternate wire keys so json.Unmarshal into OpenAPI DTOs
// does not see both "Parent" and "parent" (Go's decoder may bind case-variant keys to one field).
func deleteConflictingRefSourceKeys(wire map[string]interface{}, sourceKeys []string, openAPIJSONKey string) {
	for _, sk := range sourceKeys {
		if sk != "" && sk != openAPIJSONKey {
			delete(wire, sk)
		}
	}
}

// stripInvalidAnnotationsForOpenAPI removes "annotations" values that cannot unmarshal into
// *[]Annotation (OpenAPI). Domain [annotations.Annotations] marshals as an empty JSON object
// {} because its state is unexported, but the wire schema expects a JSON array.
func stripInvalidAnnotationsForOpenAPI(wire map[string]interface{}) {
	for _, key := range []string{"Annotations", "annotations"} {
		v, ok := wire[key]
		if !ok || v == nil {
			continue
		}
		switch t := v.(type) {
		case map[string]interface{}:
			if len(t) == 0 {
				delete(wire, key)
			}
		default:
			// Already an array from a real OpenAPI-shaped payload; leave as-is.
		}
	}
}

// flattenRefObjectArrayToUUIDScalars replaces wire[key] entries that are nested ref maps with bare
// UUID scalars expected by OpenAPI DTO unmarshaling. Bare string/float64 scalars are left as-is.
func flattenRefObjectArrayToUUIDScalars(wire map[string]interface{}, key string, idKeys ...string) {
	raw, ok := wire[key]
	if !ok || raw == nil {
		return
	}
	arr, ok := raw.([]interface{})
	if !ok {
		return
	}
	out := make([]interface{}, 0, len(arr))
	for _, elem := range arr {
		switch t := elem.(type) {
		case string:
			out = append(out, t)
		case float64:
			out = append(out, t)
		case map[string]interface{}:
			found := false
			for _, ik := range idKeys {
				if x, ok := t[ik]; ok && x != nil {
					out = append(out, x)
					found = true
					break
				}
			}
			if !found {
				// Preserve unexpected shapes to surface unmarshal errors downstream.
				out = append(out, t)
			}
		default:
			out = append(out, t)
		}
	}
	wire[key] = out
}

// normalizeBindingSubjectWire flattens nested Group/Identity ref objects inside subject maps.
func normalizeBindingSubjectWire(wire map[string]interface{}) {
	for _, subKey := range []string{"subject", "Subject"} {
		raw, ok := wire[subKey]
		if !ok || raw == nil {
			continue
		}
		sm, ok := raw.(map[string]interface{})
		if !ok {
			continue
		}
		coalesceNestedRefToSiblingUUID(sm, []string{"Group", "group"}, "groupId", "groupId", "GroupId", "group_id")
		coalesceNestedRefToSiblingUUID(sm, []string{"Identity", "identity"}, "identityId", "identityId", "IdentityId", "identity_id")
	}
}

func coalesceNestedRefToSiblingUUID(sub map[string]interface{}, nestedKeys []string, openapiKey string, refIDKeys ...string) {
	var v interface{}
	var foundKey string
	for _, k := range nestedKeys {
		if x, ok := sub[k]; ok && x != nil {
			v, foundKey = x, k
			break
		}
	}
	if foundKey == "" {
		return
	}
	refMap, ok := v.(map[string]interface{})
	if !ok {
		return
	}
	var id interface{}
	for _, ik := range refIDKeys {
		if x, ok := refMap[ik]; ok && x != nil {
			id = x
			break
		}
	}
	if id == nil {
		return
	}
	sub[openapiKey] = id
	delete(sub, foundKey)
}

// coalesceObjectToUUIDScalar replaces wire[found-key] when it is a JSON object that only carries
// an id (e.g. SystemRef) with the bare UUID scalar expected by OpenAPI DTOs. The replacement is
// written back to the key where the value was found, so it requires that the found key is already
// the canonical OpenAPI JSON key (or a case-insensitive match of it).
func coalesceObjectToUUIDScalar(wire map[string]interface{}, objectKeyPrimary, objectKeyAlt string, idKeys ...string) {
	var v interface{}
	var key string
	for _, k := range []string{objectKeyPrimary, objectKeyAlt} {
		if x, ok := wire[k]; ok && x != nil {
			v, key = x, k
			break
		}
	}
	if key == "" {
		return
	}
	if _, ok := v.(string); ok {
		return
	}
	if _, ok := v.(float64); ok {
		return
	}
	sub, ok := v.(map[string]interface{})
	if !ok {
		return
	}
	for _, ik := range idKeys {
		if x, ok := sub[ik]; ok && x != nil {
			wire[key] = x
			return
		}
	}
}
