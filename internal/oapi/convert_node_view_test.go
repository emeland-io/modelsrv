package oapi

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"go.emeland.io/modelsrv/pkg/events"
	"go.emeland.io/modelsrv/pkg/model"
	"go.emeland.io/modelsrv/pkg/model/node"
)

func TestNodeSummaryToViewUrlAndSubscriptions(t *testing.T) {
	m, err := model.NewModel(events.NewListSink())
	require.NoError(t, err)

	id := uuid.New()
	n := node.NewNode(id)
	n.SetDisplayName("edge")
	n.SetUrl("https://edge.example.com/api")

	view := nodeSummaryToView(m, "http://localhost", n)

	require.Equal(t, "https://edge.example.com/api", view.Url)
	require.Equal(t, []string{}, view.Subscriptions)
	require.Equal(t, "http://localhost/landscape/nodes/"+id.String(), view.Reference)

	n.SetSubscriptions([]string{"https://peer.example.com/api"})
	view = nodeSummaryToView(m, "http://localhost", n)
	require.Equal(t, []string{"https://peer.example.com/api"}, view.Subscriptions)

	detail := nodeToView(m, "http://localhost", n)
	require.Equal(t, view.Url, detail.Url)
	require.Equal(t, view.Subscriptions, detail.Subscriptions)
}
