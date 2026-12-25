// eflow: 模型参数设置 — /admin/models/params（global / gemini / claude / grok）
import {
  useAdminSection,
  AdminSectionSwitcher,
} from '../../components/admin-section-switcher'
import { WithSystemOptions } from '../../components/with-system-options'
import { getModelsSectionContent } from '@/features/system-settings/models/section-registry.tsx'
import type { ModelSettings } from '@/features/system-settings/types'
import { MODELS_PARAMS_SECTIONS } from './section-refs'

const defaults = {
  'global.pass_through_request_enabled': false,
  'global.thinking_model_blacklist': '[]',
  'global.chat_completions_to_responses_policy': '{}',
  'general_setting.ping_interval_enabled': false,
  'general_setting.ping_interval_seconds': 60,
  'gemini.safety_settings': '',
  'gemini.version_settings': '',
  'gemini.supported_imagine_models': '',
  'gemini.thinking_adapter_enabled': false,
  'gemini.thinking_adapter_budget_tokens_percentage': 0.6,
  'gemini.function_call_thought_signature_enabled': true,
  'gemini.remove_function_response_id_enabled': true,
  'claude.model_headers_settings': '',
  'claude.default_max_tokens': '',
  'claude.thinking_adapter_enabled': true,
  'claude.thinking_adapter_budget_tokens_percentage': 0.8,
  'grok.violation_deduction_enabled': true,
  'grok.violation_deduction_amount': 0.05,
} as unknown as ModelSettings

export default function ParamsTab() {
  const active = useAdminSection(MODELS_PARAMS_SECTIONS)
  return (
    <div>
      <AdminSectionSwitcher sections={MODELS_PARAMS_SECTIONS} active={active} />
      <WithSystemOptions defaults={defaults}>
        {(settings) =>
          getModelsSectionContent(
            active as Parameters<typeof getModelsSectionContent>[0],
            settings
          )
        }
      </WithSystemOptions>
    </div>
  )
}
