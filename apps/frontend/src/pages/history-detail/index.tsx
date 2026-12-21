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
        <Button
            className="m-0 mt-4 flex min-h-11 w-full items-center justify-center gap-2 rounded-2xl border border-solid border-line bg-accent-soft px-4 py-2 text-center text-sm leading-normal font-extrabold text-accent-ink"
            onClick={goBack}
        >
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
                    <View className="mb-4 rounded-2xl border border-solid border-line bg-white px-4 py-4 shadow-paper">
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
                <View className="rounded-2xl border border-solid border-line bg-white px-4 py-4 shadow-paper">
                    <Text>{error || '正在加载作答详情'}</Text>
                </View>
            )}
            {error ? (
                <Button
                    className="m-0 mt-4 flex min-h-11 w-full items-center justify-center gap-2 rounded-2xl border border-solid border-transparent bg-accent bg-action-gradient px-4 py-2 text-center text-sm leading-normal font-extrabold text-white shadow-action"
                    onClick={retry}
                >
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
