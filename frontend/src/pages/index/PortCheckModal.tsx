import { useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import { useTranslation } from 'react-i18next';
import { Alert, Button, Modal, Table, Tag, message } from 'antd';
import { ReloadOutlined, UnlockOutlined } from '@ant-design/icons';

import type { PortCheckItem, PortCheckResult } from '@/generated/types';
import { keys } from '@/api/queryKeys';
import { HttpUtil } from '@/utils';

interface PortCheckModalProps {
  open: boolean;
  onClose: () => void;
}

export default function PortCheckModal({ open, onClose }: PortCheckModalProps) {
  const { t } = useTranslation();
  const [messageApi, messageContextHolder] = message.useMessage();
  const [opening, setOpening] = useState(false);
  const query = useQuery({
    queryKey: keys.server.portCheck(),
    queryFn: async () => {
      const msg = await HttpUtil.get<PortCheckResult>('/panel/api/server/portCheck');
      return msg?.success && msg.obj ? msg.obj : null;
    },
    enabled: open,
    staleTime: 0,
  });
  const result = query.data ?? null;
  const loading = query.isFetching;
  const load = () => query.refetch();

  const blocked = (result?.items ?? []).filter((it) => it.firewall === 'blocked');

  const openBlocked = async () => {
    const tcp = blocked.filter((it) => it.protocols.includes('tcp')).map((it) => it.port);
    const udp = blocked.filter((it) => it.protocols.includes('udp')).map((it) => it.port);
    setOpening(true);
    try {
      // One call per protocol so a udp-only inbound never gets a tcp rule it does not use.
      for (const [protocol, ports] of [
        ['tcp', tcp],
        ['udp', udp],
      ] as const) {
        if (ports.length === 0) continue;
        const msg = await HttpUtil.post<string>('/panel/api/server/portCheck/open', {
          ports,
          protocol,
        });
        if (msg?.success && msg.obj) messageApi.info(msg.obj);
      }
    } finally {
      setOpening(false);
    }
    await load();
  };

  const kindLabel = (it: PortCheckItem) => {
    if (it.kind === 'panel') return t('pages.index.portKindPanel');
    if (it.kind === 'sub') return t('pages.index.portKindSub');
    return it.name || '-';
  };

  const firewallTag = (it: PortCheckItem) => {
    if (it.firewall === 'allowed') return <Tag color="success">{t('pages.index.portAllowed')}</Tag>;
    if (it.firewall === 'blocked') return <Tag color="error">{t('pages.index.portBlocked')}</Tag>;
    return <Tag>{t('pages.index.portNoFirewall')}</Tag>;
  };

  return (
    <Modal
      open={open}
      title={t('pages.index.portCheck')}
      onCancel={onClose}
      width={720}
      footer={[
        <Button
          key="reload"
          icon={<ReloadOutlined aria-hidden />}
          loading={loading}
          onClick={() => void load()}
        >
          {t('refresh')}
        </Button>,
        <Button
          key="open"
          type="primary"
          icon={<UnlockOutlined aria-hidden />}
          disabled={blocked.length === 0}
          loading={opening}
          onClick={() => void openBlocked()}
        >
          {t('pages.index.portOpenBlocked')}
        </Button>,
      ]}
    >
      {messageContextHolder}
      <Alert
        type="info"
        showIcon
        message={t('pages.index.portCheckDesc')}
        style={{ marginBottom: 12 }}
      />
      <Table<PortCheckItem>
        size="small"
        loading={loading}
        pagination={false}
        rowKey={(it) => `${it.kind}-${it.port}-${it.name}`}
        dataSource={result?.items ?? []}
        scroll={{ x: 'max-content' }}
        columns={[
          { title: t('pages.index.portCheckPort'), dataIndex: 'port' },
          {
            title: t('pages.index.portCheckUse'),
            render: (_, it) => `${kindLabel(it)} (${it.protocols.join('+')})`,
          },
          {
            title: t('pages.index.portCheckListening'),
            render: (_, it) =>
              it.listening ? (
                <Tag color="success">{t('pages.index.portListening')}</Tag>
              ) : (
                <Tag color="warning">{t('pages.index.portNotListening')}</Tag>
              ),
          },
          {
            title: t('pages.index.portCheckFirewall'),
            render: (_, it) => firewallTag(it),
          },
        ]}
      />
    </Modal>
  );
}
