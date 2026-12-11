import { NativeSelect } from '@/components/form/NativeSelect';
import { useTranslation } from 'react-i18next';
import { Alert, Input, InputNumber, Switch } from 'antd';

import { HeaderMapEditor } from '@/components/form';
import { FormField } from '@/components/form/rhf';

// Shown on the basic tab: a relay needs only where to forward to, so a beginner
// never has to find the protocol tab.
export function TunnelTargetFields() {
  const { t } = useTranslation();
  return (
    <>
      <Alert
        type="info"
        showIcon
        style={{ marginBottom: 16 }}
        message={t('pages.inbounds.form.tunnelRelayHelp')}
      />
      <FormField
        name={['settings', 'rewriteAddress']}
        label={t('pages.inbounds.form.relayTargetAddress')}
      >
        <Input placeholder={t('pages.inbounds.form.relayTargetAddressPlaceholder')} />
      </FormField>
      <FormField
        name={['settings', 'rewritePort']}
        label={t('pages.inbounds.form.relayTargetPort')}
      >
        <InputNumber min={0} max={65535} placeholder="50001" />
      </FormField>
      <FormField
        name={['settings', 'allowedNetwork']}
        label={t('pages.inbounds.form.allowedNetwork')}
      >
        <NativeSelect
          options={[
            { value: 'tcp,udp', label: 'TCP, UDP' },
            { value: 'tcp', label: 'TCP' },
            { value: 'udp', label: 'UDP' },
          ]}
        />
      </FormField>
    </>
  );
}

export default function TunnelFields() {
  const { t } = useTranslation();
  return (
    <>
      <FormField label={t('pages.inbounds.portMap')} name={['settings', 'portMap']}>
        <HeaderMapEditor mode="v1" />
      </FormField>
      <FormField
        name={['settings', 'followRedirect']}
        label={t('pages.inbounds.form.followRedirect')}
        valueProp="checked"
      >
        <Switch />
      </FormField>
    </>
  );
}
