package command

import "github.com/aws/aws-sdk-go-v2/aws"

type Globals struct {
	ReadOnly        bool
	Production      *bool
	Missing         []string
	Agent           bool
	NonInteractive  bool
	Compact         bool
	Limit           int
	Offset          int
	MaxRows         int
	MaxBytes        int
	Profile         string
	Debug           bool
	AWSConfig       aws.Config
	ClusterArn      string
	SecretArn       string
	Database        string
	BedrockModel    string
	BedrockLanguage string
}
