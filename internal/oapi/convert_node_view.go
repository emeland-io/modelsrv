package oapi

import (
	"fmt"

	"github.com/google/uuid"
	"go.emeland.io/modelsrv/pkg/model"
	"go.emeland.io/modelsrv/pkg/model/node"
)

func nodeTypeViewFromModel(m model.Model, typeID uuid.UUID) NodeTypeView {
	out := NodeTypeView{
		NodeTypeId: uuidToOpenAPI(typeID),
		Resource:   NodeTypeViewResourceNodeType,
	}
	if typeID != uuid.Nil {
		if nt := m.GetNodeTypeById(typeID); nt != nil {
			out.DisplayName = nt.GetDisplayName()
		}
	}
	return out
}

func nodeSummaryToView(m model.Model, baseURL string, n node.Node) NodeSummaryView {
	if n == nil {
		return NodeSummaryView{}
	}
	id := n.GetNodeId()
	subs := n.GetSubscriptions()
	if subs == nil {
		subs = []string{}
	}
	out := NodeSummaryView{
		NodeId:        uuidToOpenAPI(id),
		DisplayName:   n.GetDisplayName(),
		Reference:     fmt.Sprintf("%s/landscape/nodes/%s", baseURL, id.String()),
		Url:           n.GetUrl(),
		Subscriptions: subs,
	}
	if desc := n.GetDescription(); desc != "" {
		out.Description = &desc
	}
	if typeID := n.GetNodeTypeId(); typeID != uuid.Nil {
		out.NodeType = nodeTypeViewFromModel(m, typeID)
	}
	out.Annotations = AnnotationsToDto(n.GetAnnotations())
	return out
}

func nodeToView(m model.Model, baseURL string, n node.Node) NodeView {
	summary := nodeSummaryToView(m, baseURL, n)

	return NodeView(summary)
}
