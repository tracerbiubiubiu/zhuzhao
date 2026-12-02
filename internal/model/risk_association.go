package model

type RiskAssociationRequest struct {
	OperationID string `json:"operation_id" binding:"required,max=128"`
	ID          int64  `json:"id,string" binding:"required,gt=0" swaggertype:"string"`
	PeerID      int64  `json:"peer_id,string" binding:"required,gt=0" swaggertype:"string"`
}

type RiskAssociationPeer struct {
	ID       int64  `json:"id,string" swaggertype:"string"`
	HumanKey string `json:"human_key"`
	Title    string `json:"title"`
}

type RiskAssociationList struct {
	Items    []RiskAssociationPeer `json:"items"`
	Total    int64                 `json:"total"`
	Page     int                   `json:"page"`
	PageSize int                   `json:"page_size"`
}
