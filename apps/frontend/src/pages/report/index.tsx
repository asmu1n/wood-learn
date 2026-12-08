import { Button, Text } from '@tarojs/components';
import Taro, { useRouter } from '@tarojs/taro';
import { useCallback } from 'react';

import { PageLayout } from '@/components/page-layout';
import { getRecentScore, getReport } from '@/features/quiz/api';
import { ReportFeedback, ReportScore } from '@/features/quiz/report-details';
import { isResourceId } from '@/features/quiz/uuid';
import { usePolling } from '@/hooks/use-polling';

function ReportPageContent({ submissionId }: { submissionId: string }) {
    const load = useCallback(() => getReport(submissionId), [submissionId]);
    const score = getRecentScore(submissionId);
    const { value: report, error, retry } = usePolling(load, score ? { ...score, status: 'pending' } : undefined);

    return (
        <PageLayout title="闯关复盘" tone="paper">
            {report ? <ReportScore report={report} /> : null}
            <ReportFeedback report={report} error={error} />
            {error ? (
                <Button className="study-button study-button-primary mt-4 w-full" onClick={retry}>
                    继续查询
                </Button>
            ) : null}
            <Button className="study-button study-button-secondary mt-4 w-full" onClick={() => Taro.switchTab({ url: '/pages/index/index' })}>
                返回闯关
            </Button>
        </PageLayout>
    );
}

export default function ReportPage() {
    const { submissionId } = useRouter().params;
    return isResourceId(submissionId) ? (
        <ReportPageContent key={submissionId} submissionId={submissionId} />
    ) : (
        <PageLayout title="闯关复盘" tone="paper">
            <Text>缺少有效的作答 ID。</Text>
            <Button className="study-button study-button-secondary mt-4 w-full" onClick={() => Taro.switchTab({ url: '/pages/index/index' })}>
                返回闯关
            </Button>
        </PageLayout>
    );
}
