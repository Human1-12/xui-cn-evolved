package controller

import (
	"errors"
	"io"

	"github.com/gin-gonic/gin"

	"github.com/mhsanaei/3x-ui/v3/internal/web/service"
	"github.com/mhsanaei/3x-ui/v3/internal/web/session"
)

// oneClickReality batch-creates inbounds for the one-click config feature; an empty
// body means "10 REALITY nodes with defaults".
func (a *InboundController) oneClickReality(c *gin.Context) {
	var req service.OneClickRealityRequest
	// Only io.EOF (no body) means defaults: a truncated body used to silently create
	// 10 REALITY nodes and still report success.
	if err := c.ShouldBindJSON(&req); err != nil && !errors.Is(err, io.EOF) {
		jsonMsg(c, I18nWeb(c, "somethingWentWrong"), err)
		return
	}

	user := session.GetLoginUser(c)
	if user == nil {
		jsonMsg(c, I18nWeb(c, "somethingWentWrong"), errors.New("no login user"))
		return
	}
	result, needRestart, err := a.inboundService.BatchCreateRealityVision(user.Id, req)
	if err != nil {
		jsonMsg(c, I18nWeb(c, "somethingWentWrong"), err)
		return
	}

	jsonObj(c, result, nil)
	if needRestart {
		a.xrayService.SetToNeedRestart()
	}
	a.broadcastInboundsUpdate(user.Id)
	notifyClientsChanged()
}
