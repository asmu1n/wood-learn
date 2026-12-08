import { Button, Text, View } from '@tarojs/components';
import Taro, { useRouter } from '@tarojs/taro';
import { useCallback } from 'react';

import { PageLayout } from '@/components/page-layout';
import { getHistoryDetail } from '@/features/history/api';
import { QuizSources } from '@/features/quiz/quiz-sources';
import { ReportFeedback, ReportScore } from '@/features/quiz/report-details';
import { isResourceId } from '@/features/quiz/uuid';
import { usePolling } from '@/hooks/use-polling';

function BackToProfile() {
    function goBack() {
        if (Taro.getCurrentPages().length > 1) {
            return Taro.navigateBack();
        }
        return Taro.switchTab({ url: '/pages/profile/index' });
    }

    return (
        <Button className="study-button study-button-secondary mt-4 w-full" onClick={goBack}>
            返回我的
        </Button>
    );
}

function HistoryDetailContent({ submissionId }: { submissionId: string }) {
    const load = useCallback(async () => {
        const detail = await getHistoryDetail(submissionId);
        return { detail, status: detail.report.status };
    }, [submissionId]);
    const { value, error, retry } = usePolling(load);
    const detail = value?.detail;

    return (
        <PageLayout title="作答详情" tone="paper">
            {detail ? (
                <>
                    <View className="study-panel mb-4">
                        <Text className="block text-xl font-extrabold">{detail.quiz.title}</Text>
                        <Text className="mt-2 block text-sm text-muted">主题 {detail.topic}</Text>
                        {detail.quiz.summary ? <Text className="mt-2 block text-sm">{detail.quiz.summary}</Text> : null}
                    </View>
                    <QuizSources quiz={detail.quiz} />
                    <ReportScore
                        userId={detail.userId}
                        report={detail.report}
                        questions={detail.quiz.questions}
                        averageDurationMs={detail.averageDurationMs}
                    />
                    <ReportFeedback report={detail.report} error={error} />
                </>
            ) : (
                <View className="study-panel">
                    <Text>{error || '正在加载作答详情'}</Text>
                </View>
            )}
            {error ? (
                <Button className="study-button study-button-primary mt-4 w-full" onClick={retry}>
                    重新加载详情
                </Button>
            ) : null}
            <BackToProfile />
        </PageLayout>
    );
}

export default function HistoryDetailPage() {
    const { submissionId } = useRouter().params;
    return isResourceId(submissionId) ? (
        <HistoryDetailContent key={submissionId} submissionId={submissionId} />
    ) : (
        <PageLayout title="作答详情" tone="paper">
            <Text>缺少有效的作答 ID。</Text>
            <BackToProfile />
        </PageLayout>
    );
}
