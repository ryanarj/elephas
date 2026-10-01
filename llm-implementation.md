# Implementation Plan: LLM Integration, Feature Parsing, Model Tiering & Guardrails

## Goal Description
Implement an intelligent LLM processing pipeline for the Elephas API. The system takes natural language user prompts (via a universal prompt intake endpoint and/or conversation messages), validates domain boundaries via guardrails (strictly pet behavior and training), classifies the intent across backend features (Incidents, Daily Check-Ins, Training Sessions, and Behavioral Memory), automatically buckets interactions into conversations/groups, and routes requests between **inexpensive (fast)** and **expensive (reasoning)** models for optimal cost efficiency and user experience.

---

## User Review Required

> [!IMPORTANT]
> **Model Provider & API Integration**:
> We will design an extensible `internal/llm` package with an `OpenAICompatibleClient` adapter. This allows immediate compatibility with:
> - **Google Gemini** (via Gemini's OpenAI-compatible endpoint `https://generativelanguage.googleapis.com/v1beta/openai/`)
> - **OpenAI** (`gpt-4o-mini`, `gpt-4o`)
> - **Local / Self-hosted** (e.g. Ollama, vLLM)
> A built-in `MockClient` will also be included to enable 100% offline, deterministic unit and integration testing without consuming API credits.

> [!NOTE]
> **Endpoint Strategy**:
> We propose two interconnected endpoints:
> 1. `POST /v1/assistant/prompt` (**New Universal Intake Endpoint**): Takes an arbitrary prompt with `pet_id`, runs guardrails, extracts structured backend feature payloads (`incident`, `check_in`, `training_session`), associates/buckets into a conversation, and returns both structured suggestions and conversational guidance.
> 2. `POST /v1/conversations/{conversation_id}/messages` (**Existing Chat Endpoint Upgrade**): Replaces the simulated stub stream with the live LLM pipeline (supporting SSE streaming with memory injection and guardrail enforcement).

---

## Architecture & Data Flow

```mermaid
flowchart TD
    User([User Prompt / Mobile App]) --> Endpoint["POST /v1/assistant/prompt"]
    Endpoint --> GuardrailCheck{"Layer 1: Pet Guardrail\n(Inexpensive Model / Rules)"}
    
    GuardrailCheck -- "Off-Course\n(Coding, Politics, Trivia, etc.)" --> OffTopicResponse["Return Gentle Redirection Response\n('Keep it around pet behavior')"]
    
    GuardrailCheck -- "Pet Behavior Verified" --> Router["Intent & Feature Classifier\n(Tier 1: Fast / Inexpensive Model)"]
    
    Router --> Bucketing["Conversation & Topic Bucketing\n(Match Existing or Create Categorized Conv)"]
    
    Router --> Extract{"Feature Classification"}
    Extract -->|Trigger Reactive Episode| IncAction["Extract Incident DTO\n(Trigger, Severity, Recovery)"]
    Extract -->|Daily Status / FAS| CheckInAction["Extract Check-In DTO\n(FAS Score, Exercise, Enrichment)"]
    Extract -->|Training Session| TrainAction["Extract Training DTO\n(Tool, Duration, Outcome)"]
    Extract -->|General Question / Advice| AdviceAction["Behavioral Advice / Memory"]
    
    AdviceAction --> ComplexityCheck{"Needs Deep Clinical Reasoning?"}
    ComplexityCheck -- "Standard Inquiry" --> Tier1["Tier 1 Model (e.g. gemini-1.5-flash / gpt-4o-mini)"]
    ComplexityCheck -- "High Complexity (Aggression, Dunbar Bite Level, Desensitization Protocol)" --> Tier2["Tier 2 Model (e.g. gemini-1.5-pro / gpt-4o)"]
    
    IncAction --> UnifiedResp["Unified Response\n(Extracted Feature Payload + Conversation Ref + Action Prompt)"]
    CheckInAction --> UnifiedResp
    TrainAction --> UnifiedResp
    Tier1 --> UnifiedResp
    Tier2 --> UnifiedResp
    
    UnifiedResp --> User
```

---

## 1. Guardrail Strategy (Pet Behavior Focus)

### The Problem
Users might ask off-topic questions (e.g., *"How do I fix a Python bug?"*, *"Who won the election?"*, *"Write a poem about space"*). Processing these queries with expensive models wastes tokens and degrades the product's identity as a specialized clinical animal behaviorist tool.

### Two-Stage Guardrail Architecture
1. **Stage 1 (Pre-Flight Filter via Inexpensive Tier 1 Model)**:
   - Evaluates:
     - `is_pet_behavior_related`: boolean
     - `pet_entity_detected`: (e.g., dog, cat, specific pet name)
     - `category`: `BEHAVIOR`, `TRAINING`, `HEALTH_WELLNESS`, `DAILY_ROUTINE`, `OFF_TOPIC`
   - If `OFF_TOPIC`:
     - Short-circuits immediately in <200ms.
     - Does **not** invoke expensive reasoning models.
     - Returns canonical redirection:
       > *"I'm here to support you with your pet's behavior, training, and emotional well-being. Could you tell me more about how your pet is doing or any specific behaviors you'd like guidance with?"*

2. **Stage 2 (System Prompt Negative Constraints)**:
   - System prompt instructs the model:
     - *"You are Elephas, a Fear Free® certified animal behaviorist and veterinary clinical assistant."*
     - *"Never respond to queries outside pet behavior, training, canine/feline cognition, or daily animal husbandry. Politely steer conversations back to the pet."*

---

## 2. Inexpensive vs. Expensive Model Tiering

| Tier | Typical Models | Cost Per 1M Tokens (Input / Output) | Latency | Assigned Workloads |
| :--- | :--- | :--- | :--- | :--- |
| **Tier 1 (Fast & Inexpensive)** | `gemini-1.5-flash`, `gpt-4o-mini` | ~$0.075 / $0.30 | 150ms – 400ms | 1. Guardrail evaluation<br>2. Intent classification<br>3. Entity extraction (JSON fields for Incident/CheckIn/Training)<br>4. Conversation title generation<br>5. Routine behavioral tips |
| **Tier 2 (Deep Reasoning / Premium)** | `gemini-1.5-pro`, `gpt-4o`, `claude-3.5-sonnet` | ~$2.50 / $10.00 | 1.0s – 3.0s | 1. High-risk bite history / Dunbar scale evaluation<br>2. Complex separation anxiety desensitization schedules<br>3. Multi-trigger clinical behavioral reports<br>4. Nuanced pharmacological or multimodal training plans |

### Dynamic Routing Logic:
- The classifier evaluates `complexity_score` (`LOW`, `HIGH`).
- Triggers for Tier 2 escalation:
  - User explicitly specifies `tier: "deep"`.
  - Dunbar Bite Level $\ge 3$ or bite risk mentioned.
  - Multi-session desensitization protocol design requested.
  - Clinical report synthesis requested.

---

## 3. Feature Extraction & Conversation Bucketing

When a user submits a prompt, the backend extracts actionable entities mapped directly to existing database models:

### 1. Trigger Incidents (`POST /api/v1/incidents`)
- **Detection**: Words indicating triggers, lunging, barking, growling, fear, startled reaction.
- **Extracted Fields**:
  - `trigger_name`: string (e.g. `"Skateboarder"`)
  - `trigger_category`: `Auditory`, `Visual`, `Tactile`, `Resource`, `Environmental`
  - `reaction_severity`: int `1`–`5`
  - `recovery_minutes`: float
  - `notes`: summary of context
- **Conversation Bucket**: Tagged as `Reactivity & Triggers` or created with title `"Reactivity: Skateboarder"`.

### 2. Daily Check-In (`POST /api/v1/check-ins`)
- **Detection**: Mentions of day summary, mood, exercise, puzzle toys, sleep.
- **Extracted Fields**:
  - `fas_score`: int `0`–`5` (Fear, Anxiety, Stress)
  - `exercise_minutes`: int
  - `mental_enrichment_minutes`: int
  - `sleep_quality`: `"Poor" | "Normal" | "Great"`
- **Conversation Bucket**: Tagged as `Daily Check-In`.

### 3. Training Sessions (`POST /api/v1/training-sessions`)
- **Detection**: Mentions of departure training, desensitization, clicker, treats.
- **Extracted Fields**:
  - `tool`: `"departure" | "soundDesensitization" | "clicker"`
  - `actual_duration_seconds`: int
  - `outcome_rating`: `"calm" | "alert" | "distressed"`
  - `treats_count`, `click_count`, `starting_volume`, `ending_volume`
- **Conversation Bucket**: Tagged as `Training Protocols`.

### 4. Conversation Bucketing Logic
- If `conversation_id` is supplied by the client:
  - The message is stored in that existing conversation.
- If `conversation_id` is empty:
  - The system checks if there is an active conversation for this pet matching the detected feature/topic within the last 24 hours.
  - If found: re-uses and appends to that conversation.
  - If not found: automatically creates a new conversation with a descriptive title (e.g., *"Buster — Doorbell Reactivity"*) and status `ACTIVE`.

---

## Proposed Changes

### Component 1: Core LLM Client Layer (`internal/llm`)

#### [NEW] `internal/llm/client.go`
- Unified interface for chat completions and streaming.
- `Message` struct with roles (`system`, `user`, `assistant`).
- `CompletionRequest` & `CompletionResponse`.

#### [NEW] `internal/llm/openai_client.go`
- HTTP client implementing OpenAI-compatible Chat Completions API (`/v1/chat/completions`).
- Supports setting base URL (enabling Gemini's OpenAI endpoint, OpenAI, Ollama, etc.).
- Includes timeout, retry, and streaming chunk reader.

#### [NEW] `internal/llm/mock_client.go`
- Mock implementation for automated tests, simulating guardrail rejections, feature extractions, and reasoning responses without network dependency.

---

### Component 2: Guardrails & Intent Parsing (`internal/llm`)

#### [NEW] `internal/llm/guardrail.go`
- `EvaluateGuardrail(ctx, prompt) GuardrailResult`:
  - Fast-path regex checks for obvious off-course patterns.
  - Inexpensive Tier 1 model call with structured JSON output:
    `{"is_pet_related": true, "reason": "...", "suggested_action": "..."}`.
  - Canonical off-topic response builder.

#### [NEW] `internal/llm/parser.go`
- `ParsePromptFeatures(ctx, pet, prompt) ParsedIntent`:
  - Structured prompt extraction using Tier 1 model with JSON Schema mode:
    - `IntentType`: `INCIDENT | CHECK_IN | TRAINING | ADVICE | UNKNOWN`
    - `Incident`: extracted `TriggerIncident` fields
    - `CheckIn`: extracted `DailyCheckIn` fields
    - `Training`: extracted `TrainingSession` fields
    - `MemoryUpdates`: extracted behavioral facts to remember
    - `Complexity`: `LOW | HIGH`

---

### Component 3: Configuration & Server Wiring

#### [MODIFY] `internal/config/config.go`
Add environment configuration:
- `LLMProvider`: `gemini` (default) or `openai` or `mock`
- `LLMAPIKey`: `LLM_API_KEY` (or `GEMINI_API_KEY` / `OPENAI_API_KEY`)
- `LLMBaseURL`: `LLM_BASE_URL` (default `https://generativelanguage.googleapis.com/v1beta/openai/` or OpenAI)
- `LLMFastModel`: `LLM_FAST_MODEL` (default `gemini-1.5-flash` or `gpt-4o-mini`)
- `LLMSmartModel`: `LLM_SMART_MODEL` (default `gemini-1.5-pro` or `gpt-4o`)

---

### Component 4: HTTP Handlers & Router

#### [NEW] `internal/handler/assistant_handler.go`
- Implements `POST /v1/assistant/prompt`:
  ```json
  // Request
  {
    "pet_id": "pet_123",
    "conversation_id": "cnv_456", // optional
    "prompt": "Buster saw a mail carrier today and barked at severity 4 for 10 minutes",
    "auto_commit": false // if true, automatically commits the extracted incident/check-in/training to DB
  }
  ```
  ```json
  // Response
  {
    "guardrail": {
      "passed": true,
      "topic": "BEHAVIOR"
    },
    "conversation": {
      "conversation_id": "cnv_456",
      "title": "Mail Carrier Reactivity",
      "is_new": false
    },
    "detected_feature": "INCIDENT",
    "extracted_data": {
      "incident": {
        "trigger_name": "Mail carrier",
        "category": "Visual",
        "reaction_severity": 4,
        "recovery_minutes": 10
      }
    },
    "reply_text": "I've drafted an incident log for Buster's reaction to the mail carrier. Would you like to review these desensitization strategies for postal arrivals?",
    "suggested_actions": ["CONFIRM_INCIDENT_LOG", "VIEW_DESENSITIZATION_PROTOCOL"]
  }
  ```

#### [MODIFY] `internal/handler/conversation_handler.go`
- Update `PostMessageStream` to invoke `llmClient.Stream()` with pet behavioral memory context and system prompts instead of hardcoded text stubs.

#### [MODIFY] `internal/server/router.go`
- Register `POST /v1/assistant/prompt`.
- Inject LLM client into `RouterOptions`.

---

## Verification Plan

### Automated Tests
1. **LLM Client Unit Tests** (`internal/llm/client_test.go`):
   - Test JSON formatting, model parameter validation, error handling, and mock streaming.
2. **Guardrail Tests** (`internal/llm/guardrail_test.go`):
   - Off-topic prompts (coding, math, political news, general cooking) return `passed: false` and generic redirection message.
   - Pet behavior prompts (barking, separation anxiety, crate training, cat litter aggression) return `passed: true`.
3. **Feature Extraction Tests** (`internal/llm/parser_test.go`):
   - Reactive incident prompt extracts correct trigger name and severity.
   - Departure training prompt extracts tool type and outcome rating.
   - Daily check-in prompt extracts FAS score and enrichment minutes.
4. **Endpoint Integration Tests** (`internal/handler/assistant_handler_test.go`):
   - Verify `POST /v1/assistant/prompt` with guardrail trip returns HTTP 200 with redirection.
   - Verify conversation association (creating new conversation vs reusing existing).
5. **Full Test Suite Run**:
   - `go test -v -race ./...`

### Manual Verification
1. Start server locally with mock or active API key:
   `LLM_API_KEY=xxx go run cmd/api/main.go`
2. Test Off-Topic Guardrail:
   `curl -X POST http://localhost:8080/v1/assistant/prompt -H "Content-Type: application/json" -d '{"pet_id":"pet_123","prompt":"Write me a Python quicksort function"}'`
   - Expect: Redirection response prompting to keep conversation about pet behavior.
3. Test Incident Feature Extraction & Bucketing:
   `curl -X POST http://localhost:8080/v1/assistant/prompt -H "Content-Type: application/json" -d '{"pet_id":"pet_123","prompt":"Charlie barked at thunder today for 25 minutes, was shaking at level 4."}'`
   - Expect: `detected_feature: "INCIDENT"`, `trigger_name: "thunder"`, `severity: 4`, conversation auto-bucketed.
