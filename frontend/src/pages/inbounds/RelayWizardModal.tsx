import { useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Alert, Form, Input, InputNumber, Modal, Select, Switch, Typography, message } from 'antd';

import { HttpUtil } from '@/utils';
import { parseMsg } from '@/utils/zodValidate';
import {
  PortForwardRelayResultSchema,
  type PortForwardRelayRequest,
  type PortForwardRelayResult,
} from '@/generated/zod';
import type { NodeRecord } from '@/api/queries/useNodesQuery';
import type { DBInbound } from '@/models/dbinbound';

const LOCAL_PANEL = 0;

interface RelayWizardModalProps {
  open: boolean;
  landing: DBInbound | null;
  landingHasHosts: boolean;
  nodes: NodeRecord[];
  onClose: () => void;
  onCreated: () => void | Promise<void>;
}

export default function RelayWizardModal({
  open,
  landing,
  landingHasHosts,
  nodes,
  onClose,
  onCreated,
}: RelayWizardModalProps) {
  const { t } = useTranslation();
  const [messageApi, messageContextHolder] = message.useMessage();
  const landingMachine = landing?.nodeId ?? LOCAL_PANEL;
  const [relayMachine, setRelayMachine] = useState<number | null>(null);
  const [relayPort, setRelayPort] = useState<number | null>(null);
  const [relayAddress, setRelayAddress] = useState('');
  const [landingAddress, setLandingAddress] = useState('');
  const [relayRemark, setRelayRemark] = useState('');
  const [keepDirect, setKeepDirect] = useState(true);
  const [submitting, setSubmitting] = useState(false);
  const [result, setResult] = useState<PortForwardRelayResult | null>(null);

  const nodeAddress = (id: number) => nodes.find((n) => n.id === id)?.address ?? '';
  const panelHost = typeof window === 'undefined' ? '' : window.location.hostname;

  const machineOptions = useMemo(
    () =>
      [
        { value: LOCAL_PANEL, label: t('pages.inbounds.localPanel'), disabled: false },
        ...nodes
          .filter((n) => n.enable)
          .map((n) => ({
            value: n.id,
            label: `${n.name}${n.status === 'online' ? '' : ` (${n.status || 'offline'})`}`,
            disabled: n.status !== 'online',
          })),
      ].filter((o) => o.value !== landingMachine),
    [nodes, landingMachine, t],
  );

  // Reset only when the dialog opens: node heartbeats give `nodes` a new identity.
  // Adjusting state during render (not in an effect) avoids a second render pass.
  const [wasOpen, setWasOpen] = useState(open);
  if (open !== wasOpen) {
    setWasOpen(open);
    if (open) {
      const first = machineOptions.find((o) => !o.disabled)?.value ?? null;
      setRelayMachine(first);
      setRelayPort(null);
      setRelayAddress(first === LOCAL_PANEL ? panelHost : '');
      setLandingAddress(landingMachine === LOCAL_PANEL ? panelHost : '');
      setRelayRemark(t('pages.inbounds.relay.defaultRemark'));
      setKeepDirect(true);
      setResult(null);
    }
  }

  function pickRelayMachine(value: number) {
    setRelayMachine(value);
    setRelayAddress(value === LOCAL_PANEL ? panelHost : '');
  }

  async function submit() {
    if (!landing || relayMachine === null) return;
    const req: PortForwardRelayRequest = {
      landingInboundId: landing.id,
      relayNodeId: relayMachine === LOCAL_PANEL ? null : relayMachine,
      relayPort: relayPort ?? 0,
      relayAddress: relayAddress.trim(),
      landingAddress: landingAddress.trim(),
      relayRemark: relayRemark.trim(),
      directRemark: t('pages.inbounds.relay.directRemark'),
      dropDirect: !landingHasHosts && !keepDirect,
    };
    setSubmitting(true);
    try {
      const msg = await HttpUtil.post('/panel/api/inbounds/relay/portforward', req, {
        headers: { 'Content-Type': 'application/json' },
      });
      if (!msg?.success) return;
      const created = parseMsg(msg, PortForwardRelayResultSchema, 'inbounds/relay/portforward').obj;
      setResult(created);
      messageApi.success(t('pages.inbounds.relay.created'));
      await onCreated();
    } finally {
      setSubmitting(false);
    }
  }

  const relayIsLocal = relayMachine === LOCAL_PANEL;
  const landingIsLocal = landingMachine === LOCAL_PANEL;
  const missingAddress =
    (relayIsLocal && relayAddress.trim() === '') ||
    (landingIsLocal && landingAddress.trim() === '');

  return (
    <>
      {messageContextHolder}
      <Modal
        open={open}
        title={t('pages.inbounds.relay.title', { remark: landing?.remark ?? '' })}
        okText={result ? t('close') : t('pages.inbounds.relay.create')}
        cancelText={t('cancel')}
        okButtonProps={{
          disabled: !result && (relayMachine === null || missingAddress),
          loading: submitting,
        }}
        cancelButtonProps={{ style: result ? { display: 'none' } : undefined }}
        onCancel={onClose}
        onOk={result ? onClose : submit}
        destroyOnHidden
      >
        <Typography.Paragraph type="secondary">
          {t('pages.inbounds.relay.desc')}
        </Typography.Paragraph>
        {result ? (
          <Alert
            type="success"
            showIcon
            message={t('pages.inbounds.relay.route', {
              relay: `${result.relayAddress}:${result.relayPort}`,
              landing: `${result.landingAddress}:${result.landingPort}`,
            })}
            description={
              <div style={{ fontSize: 12, lineHeight: 1.7 }}>
                {result.firewallOnNode ? (
                  <div>{t('pages.inbounds.relay.firewallNode', { port: result.relayPort })}</div>
                ) : (
                  result.firewall && (
                    <div>
                      {t('pages.inbounds.relay.firewallLocal', { result: result.firewall })}
                    </div>
                  )
                )}
                <div>{t('pages.inbounds.relay.securityGroup', { port: result.relayPort })}</div>
              </div>
            }
          />
        ) : (
          <Form layout="vertical">
            <Form.Item
              htmlFor="relay-machine"
              label={t('pages.inbounds.relay.relayMachine')}
              required
            >
              <Select
                id="relay-machine"
                value={relayMachine ?? undefined}
                onChange={pickRelayMachine}
                options={machineOptions}
                notFoundContent={t('pages.inbounds.relay.noMachine')}
                showSearch={{ optionFilterProp: 'label' }}
              />
            </Form.Item>
            <Form.Item
              htmlFor="relay-address"
              label={t('pages.inbounds.relay.relayAddress')}
              required={relayIsLocal}
              extra={relayIsLocal ? undefined : t('pages.inbounds.relay.addressFromNode')}
            >
              <Input
                id="relay-address"
                value={relayAddress}
                onChange={(e) => setRelayAddress(e.target.value)}
                placeholder={relayIsLocal ? panelHost : nodeAddress(relayMachine ?? 0)}
              />
            </Form.Item>
            <Form.Item
              htmlFor="relay-landing-address"
              label={t('pages.inbounds.relay.landingAddress')}
              required={landingIsLocal}
              extra={landingIsLocal ? undefined : t('pages.inbounds.relay.addressFromNode')}
            >
              <Input
                id="relay-landing-address"
                value={landingAddress}
                onChange={(e) => setLandingAddress(e.target.value)}
                placeholder={landingIsLocal ? panelHost : nodeAddress(landingMachine)}
              />
            </Form.Item>
            <Form.Item
              htmlFor="relay-port"
              label={t('pages.inbounds.relay.relayPort')}
              extra={t('pages.inbounds.relay.relayPortAuto')}
            >
              <InputNumber
                id="relay-port"
                min={1}
                max={65535}
                value={relayPort}
                onChange={(v) => setRelayPort(typeof v === 'number' ? v : null)}
                style={{ width: '100%' }}
                placeholder="30001"
              />
            </Form.Item>
            <Form.Item htmlFor="relay-remark" label={t('pages.inbounds.relay.relayRemark')}>
              <Input
                id="relay-remark"
                value={relayRemark}
                onChange={(e) => setRelayRemark(e.target.value)}
              />
            </Form.Item>
            {!landingHasHosts && (
              <Form.Item htmlFor="relay-keep-direct" label={t('pages.inbounds.relay.keepDirect')}>
                <Switch id="relay-keep-direct" checked={keepDirect} onChange={setKeepDirect} />
              </Form.Item>
            )}
            <Alert type="warning" showIcon message={t('pages.inbounds.relay.ipLimitWarning')} />
          </Form>
        )}
      </Modal>
    </>
  );
}
