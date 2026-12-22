import { Button, Text, View } from '@tarojs/components';
import Taro, { useRouter } from '@tarojs/taro';
import { useCallback } from 'react';

import { getHistoryDetail } from '@/features/history/api';
import { submissionDate } from '@/features/history/submission_date';
import { QuizSources } from '@/features/quiz/quiz_sources';
import { ReportDetails, ReviewPage } from '@/features/quiz/report_details';
import { isResourceId } from '@/features/quiz/uuid';
import { usePolling } from '@/hooks/use_polling';

function backToProfile() {
    if (Taro.getCurrentPages().length > 1) {
        return Taro.navigateBack();
    }
    return Taro.switchTab({ url: '/pages/profile/index' });
}

function HistoryDetailContent({ submissionId }: { submissionId: string }) {
    const load = useCallback(async () => {
        const detail = await getHistoryDetail(submissionId);
        return { detail, status: detail.report.status };
    }, [submissionId]);
    const { value, error, retry } = usePolling(load);
    const detail = value?.detail;

    if (!detail) {
        return (
            <View className="mx-auto mt-8 block max-w-112 text-center">
                <Text aria-live="polite">{error || '正在加载作答详情…'}</Text>
                {error ? (
                    <Button className="sleeve-button mt-4 sleeve-action" onClick={retry}>
                        重新加载详情
                    </Button>
                ) : null}
            </View>
        );
    }

    return (
        <ReportDetails report={detail.report} detail={detail} date={submissionDate(detail.report.createdAt)} error={error} retry={retry}>
            <View className="rule-t-strong pt-4 wide:col-span-full wide:flex wide:gap-12">
                <View className="wide:min-w-0 wide:flex-2">
                    <Text className="block text-xl leading-[var(--leading-subheading)] font-black">出题资料</Text>
                    <Text className="my-3 block whitespace-pre-wrap">
                        <Text className="font-bold">主题 </Text>
                        {detail.topic}
                    </Text>
                    {detail.quiz.summary ? <Text className="my-3 block whitespace-pre-wrap">{detail.quiz.summary}</Text> : null}
                </View>
                <QuizSources inReview quiz={detail.quiz} />
            </View>
        </ReportDetails>
    );
}

export default function HistoryDetailPage() {
    const { submissionId } = useRouter().params;
    return (
        <ReviewPage label="ARCHIVE / 作答详情" backLabel="返回个人中心" onBack={backToProfile}>
            {isResourceId(submissionId) ? (
                <HistoryDetailContent key={submissionId} submissionId={submissionId} />
            ) : (
                <Text className="mx-auto mt-8 block max-w-112 text-center">缺少有效的作答 ID。</Text>
            )}
        </ReviewPage>
    );
}
