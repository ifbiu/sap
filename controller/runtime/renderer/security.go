package renderer

func restrictedContainerSecurityContext() map[string]interface{} {
	return map[string]interface{}{
		"allowPrivilegeEscalation": false,
		"privileged":               false,
	}
}

func restrictedPodSecurityContext() map[string]interface{} {
	return map[string]interface{}{
		"seccompProfile": map[string]interface{}{
			"type": "RuntimeDefault",
		},
	}
}
