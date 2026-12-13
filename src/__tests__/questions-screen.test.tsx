import { render, screen } from '@testing-library/react-native';

import { sampleWalletEvents } from '@/api/sample-data';
import QuestionsScreen from '@/app/questions/[address]';
import { useQuestions, type QuestionItem } from '@/hooks/use-questions';

const ADDRESS = 'EPjFWdd5AufqSSqeM2qN1xzybapC8G4wEGGkZwyTDt1v';

jest.mock('expo-router', () => ({
  Stack: { Screen: () => null },
  useLocalSearchParams: () => ({ address: 'EPjFWdd5AufqSSqeM2qN1xzybapC8G4wEGGkZwyTDt1v' }),
}));
jest.mock('@/hooks/use-questions');

const mockedUseQuestions = jest.mocked(useQuestions);

function ready(items: QuestionItem[]) {
  mockedUseQuestions.mockReturnValue({
    state: { status: 'ready', network: 'devnet', items, historyComplete: true, saving: null, saveError: null },
    answer: jest.fn(),
    reload: jest.fn(),
  });
}

const [transaction] = sampleWalletEvents(ADDRESS).transactions;
const event = { ...transaction.events[0], id: 'sig:0', direction: 'in' as const };
const item: QuestionItem = {
  question: { id: 'q:sig:0', event_id: 'sig:0', asset: 'SOL', hypotheses: ['market_value', 'no_cost'], state: 'open', voi: null },
  receipt: { event, transaction },
  answer: null,
};

describe('QuestionsScreen', () => {
  it('explains the answers and the order of the queue when there is something to answer', async () => {
    ready([item]);
    await render(<QuestionsScreen />);

    expect(screen.getByText(/Your answers narrow the result/)).toBeOnTheScreen();
  });

  it('says there is nothing to ask, without the text about answers, for a wallet with no receipts', async () => {
    ready([]);
    await render(<QuestionsScreen />);

    expect(screen.getByText('Nothing to ask')).toBeOnTheScreen();
    expect(screen.queryByText(/Your answers narrow the result/)).toBeNull();
  });

  it('offers a way to try again when the questions could not be loaded', async () => {
    mockedUseQuestions.mockReturnValue({
      state: { status: 'error', message: 'Could not reach ChainTax. Check your connection and try again.' },
      answer: jest.fn(),
      reload: jest.fn(),
    });
    await render(<QuestionsScreen />);

    expect(screen.getByText('Could not load the questions')).toBeOnTheScreen();
    expect(screen.getByText('Try again')).toBeOnTheScreen();
  });
});
