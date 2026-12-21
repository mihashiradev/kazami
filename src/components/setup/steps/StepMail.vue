<script setup>
import { computed } from 'vue'
import { Info, Send } from 'lucide-vue-next'
import SetupTest from '@/components/setup/SetupTest.vue'
import SetupToggle from '@/components/setup/SetupToggle.vue'
import SmtpFields from '@/components/settings/SmtpFields.vue'
import UiAutoHeight from '@/components/ui/UiAutoHeight.vue'
import { useSetup } from '@/composables/useSetup'
import { t } from '@/i18n'

// Mail: an SMTP server for invites, password reset and notifications
const setup = useSetup()
const { draft, secrets } = setup
const m = draft.mail

const errors = computed(() => ({ host: setup.err('host'), port: setup.err('port'), from: setup.err('from'), password: setup.err('password') }))
const to = computed(() => draft.owner.email.trim() || '—')
</script>

<template>
  <section class="su-step">
    <header class="su-head">
      <h1>{{ t('setup.mail.title') }}</h1>
      <p class="su-lead">{{ t('setup.mail.lead') }}</p>
    </header>

    <SetupToggle v-model="m.enabled" :icon="Send" :title="t('setup.mail.enabled')" text="SMTP · STARTTLS / TLS" />

    <UiAutoHeight>
      <Transition name="su-reveal" mode="out-in">
        <div v-if="m.enabled" key="on" class="su-card">
          <SmtpFields v-model:config="draft.mail" v-model:password="secrets.smtpPassword" :errors="errors" />
          <SetupTest
            :result="m.test"
            :label="t('smtp.test')"
            :running="t('smtp.testing')"
            :ok="t('smtp.testOk', { email: to })"
            :hint="t('smtp.testTo', { email: to })"
            @test="setup.testMail()"
          />
        </div>
        <p v-else key="off" class="su-note"><Info :size="15" />{{ t('setup.mail.off') }}</p>
      </Transition>
    </UiAutoHeight>
  </section>
</template>
