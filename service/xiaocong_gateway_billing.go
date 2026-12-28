package service

import (
	"github.com/QuantumNous/new-api/common"
)

const (
	XiaocongGatewayErrCodeInsufficientQuota = 40201
)

// gatewayEffectivePriceQuota resolves the quota charged for a successful task
// on one binding. A positive binding price overrides the workflow default.
func gatewayEffectivePriceQuota(workflow XiaocongGatewayWorkflow, binding XiaocongGatewayBinding) int64 {
	price := binding.PriceQuota
	if price <= 0 {
		price = workflow.PriceQuota
	}
	if price < 0 {
		return 0
	}
	if price > int64(common.MaxQuota) {
		return int64(common.MaxQuota)
	}
	return price
}

// gatewayPrechargeQuota reserves the highest price among all candidate lines so
// failover to a more expensive line stays covered; settlement refunds the
// difference to the line that actually succeeded.
func gatewayPrechargeQuota(workflow XiaocongGatewayWorkflow, candidates []gatewayCandidate) int64 {
	var max int64
	for _, candidate := range candidates {
		price := gatewayEffectivePriceQuota(workflow, candidate.Binding)
		if price > max {
			max = price
		}
	}
	return max
}