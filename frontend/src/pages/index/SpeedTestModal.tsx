import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Alert, Button, Descriptions, Modal } from 'antd';
import { ThunderboltOutlined } from '@ant-design/icons';

import type { SpeedTestResult } from '@/generated/types';
import { HttpUtil } from '@/utils';

interface SpeedTestModalProps {
  open: boolean;
  onClose: () => void;
}

export default function SpeedTestModal({ open, onClose }: SpeedTestModalProps) {
  const { t } = useTranslation();
  const [result, setResult] = useState<SpeedTestResult | null>(null);
  const [running, setRunning] = useState(false);

  const run = async () => {
    setRunning(true);
    setResult(null);
    try {
      const msg = await HttpUtil.post<SpeedTestResult>('/panel/api/server/speedtest');
      if (msg?.success && msg.obj) setResult(msg.obj);
    } finally {
      setRunning(false);
    }
  };

  return (
    <Modal
      open={open}
      title={t('pages.index.speedTest')}
      onCancel={onClose}
      footer={
        <Button
          type="primary"
          icon={<ThunderboltOutlined aria-hidden />}
          loading={running}
          onClick={() => void run()}
        >
          {t('pages.index.speedTestStart')}
        </Button>
      }
    >
      <Alert
        type="info"
        showIcon
        message={t('pages.index.speedTestDesc')}
        style={{ marginBottom: 12 }}
      />
      {result && (
        <Descriptions column={1} size="small" bordered>
          <Descriptions.Item label={t('pages.index.speedTestLatency')}>
            {`${result.latencyMs.toFixed(1)} ms`}
          </Descriptions.Item>
          <Descriptions.Item label={t('pages.index.download')}>
            {`${result.downloadMbps.toFixed(1)} Mbps`}
          </Descriptions.Item>
          <Descriptions.Item label={t('pages.index.upload')}>
            {`${result.uploadMbps.toFixed(1)} Mbps`}
          </Descriptions.Item>
          <Descriptions.Item label={t('pages.index.speedTestServer')}>
            {result.server}
          </Descriptions.Item>
        </Descriptions>
      )}
    </Modal>
  );
}
