import { Button, Text, View } from '@tarojs/components';
import type { PropsWithChildren } from 'react';

import { PageLayout } from '@/components/page_layout';
import { ResultList, ScoreSummary, StudyNotes } from './review';
import type { Quiz, Report } from './types';

export function ReviewPage({ label, backLabel, onBack, children }: PropsWithChildren<{ label: string; backLabel: string; onBack: () => void }>) {
    return (
        <PageLayout header={label}>
            {children}
            <Button className="sleeve-button mx-auto mt-8 block sleeve-action max-w-112 text-center" onClick={onBack}>
                ← {backLabel}
            </Button>
        </PageLayout>
    );
}

interface ReportDetailsProps {
    report: Report;
    detail?: { quiz: Quiz; userId: string; averageDurationMs?: number };
    date?: string;
    error?: string;
    retry: () => void;
}

export function ReportDetails({ report, detail, date, error, retry, children }: PropsWithChildren<ReportDetailsProps>) {
    return (
        <View className="mt-6 grid grid-cols-1 gap-6 wide:mt-12 wide:grid-cols-[minmax(18rem,2fr)_minmax(0,3fr)] wide:grid-rows-[auto_1fr] wide:gap-x-12">
            <View>
                {date ? (
                    <View className="mb-3 flex items-center gap-3 sleeve-data">
                        <Text className="bg-spot px-2 py-1 text-contrast">作答时间</Text>
                        <Text>{date}</Text>
                    </View>
                ) : null}
                <ScoreSummary report={report} title={detail?.quiz.title} averageDurationMs={detail?.averageDurationMs} />
            </View>
            <ResultList report={report} questions={detail?.quiz.questions} userId={detail?.userId} />
            <StudyNotes report={report} error={error} retry={retry} />
            {children}
        </View>
    );
}
