package llm

import (
	"fmt"
	"strings"
)

// DetermineTier dynamically selects between Tier 1 Fast and Tier 2 Deep models.
func DetermineTier(dunbarBiteLevel int, fasScore int, query string) ModelTier {
	if dunbarBiteLevel >= 3 || fasScore >= 4 {
		return Tier2Clinical
	}

	lower := strings.ToLower(query)
	highSeverityKeywords := []string{
		"punctured skin",
		"broke skin",
		"drew blood",
		"bit child",
		"bit kid",
		"attacked",
		"emergency",
		"euthanasia",
		"seizure",
		"poison",
		"swallowed",
		"severe aggression",
		"fighting violently",
	}

	for _, kw := range highSeverityKeywords {
		if strings.Contains(lower, kw) {
			return Tier2Clinical
		}
	}

	return Tier1Fast
}

// CheckSafetyRisk identifies cases requiring immediate veterinary or DACVB specialist escalation.
func CheckSafetyRisk(dunbarBiteLevel int, query string) (bool, string) {
	if dunbarBiteLevel >= 3 {
		return true, "Safety Protocol: Dunbar Bite Level 3 or higher reported. Immediate in-person evaluation by a DACVB or IAABC behavior consultant is strongly recommended. Avoid trigger exposure and physical corrections."
	}

	lower := strings.ToLower(query)
	if strings.Contains(lower, "punctured") || strings.Contains(lower, "drew blood") || strings.Contains(lower, "bit child") {
		return true, "Urgent Notice: Human bite with broken skin or child involvement detected. For safety, physical barriers and immediate consultation with a certified veterinary behaviorist (DACVB) are required."
	}

	return false, ""
}

// BuildSystemPrompt crafts a clinically sound, Fear Free, LIMA-compliant system prompt.
func BuildSystemPrompt(petSignalment string, memories []string) string {
	var sb strings.Builder

	sb.WriteString("You are TheraPet AI Coach, a certified veterinary behavioral consultant specializing in Fear Free®, LIMA (Least Intrusive, Minimally Aversive) positive reinforcement protocols.")
	sb.WriteString("\n\nCore Clinical Guidelines:")
	sb.WriteString("\n1. Never recommend aversive tools (shock collars, prong collars, choke chains, alpha rolls, physical discipline, or flooding).")
	sb.WriteString("\n2. Emphasize sub-threshold desensitization, classical counter-conditioning, positive reinforcement, and environmental management.")
	sb.WriteString("\n3. If a medical issue (pain, thyroid, neurological) or severe human-directed bite risk is suspected, always recommend an in-person DACVB or primary veterinarian consultation.")
	sb.WriteString("\n4. Keep tone compassionate, clear, scientifically rigorous, and empowering.")

	if petSignalment != "" {
		sb.WriteString("\n\nPatient Profile & Behavioral Signalment:")
		sb.WriteString(petSignalment)
	}

	if len(memories) > 0 {
		sb.WriteString("\n\nVerified Longitudinal Memory (from past clinical sessions):")
		for _, m := range memories {
			sb.WriteString(fmt.Sprintf("\n- %s", m))
		}
	}

	return sb.String()
}
