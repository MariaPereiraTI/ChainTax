import { render, screen } from '@testing-library/react-native';

import { sampleWalletEvents } from '@/api/sample-data';
import { TransactionCard } from '@/components/transaction-card';

const [swap, receipt, failed] = sampleWalletEvents('EPjFWdd5AufqSSqeM2qN1xzybapC8G4wEGGkZwyTDt1v').transactions;

test('shows both legs of a swap with their reference value and range', async () => {
  await render(<TransactionCard transaction={swap} />);

  expect(screen.getByText('Swap')).toBeOnTheScreen();
  expect(screen.getByText(/1\.5 SOL/)).toBeOnTheScreen();
  expect(screen.getByText(/213\.02 USDC/)).toBeOnTheScreen();
  expect(screen.getAllByText('Reference')).toHaveLength(2);
  expect(screen.getByText(/\$212\.70–\$214\.35/)).toBeOnTheScreen();
});

test('shows the reason when there is no price, never a value', async () => {
  await render(<TransactionCard transaction={receipt} />);

  expect(screen.getByText('No price')).toBeOnTheScreen();
  expect(screen.getByText('Asset not supported yet')).toBeOnTheScreen();
  expect(screen.queryByText(/≈/)).toBeNull();
});

test('marks a failed transaction that only paid the network fee', async () => {
  await render(<TransactionCard transaction={failed} />);

  expect(screen.getByText('Network fee only')).toBeOnTheScreen();
  expect(screen.getByText('Failed transaction')).toBeOnTheScreen();
  expect(screen.getByText(/Network fee: 0\.000005 SOL/)).toBeOnTheScreen();
});

describe('values in an unexpected format', () => {
  test('shows a malformed amount and USD value as unavailable instead of crashing', async () => {
    const [sold, bought] = swap.events;
    const broken = {
      ...swap,
      events: [
        { ...sold, amount: '1e3' },
        {
          ...bought,
          price: bought.price.proof_level === 'reference'
            ? { ...bought.price, value_usd: { point: 'oops', lo: '1', hi: '2' } }
            : bought.price,
        },
      ],
    };

    await render(<TransactionCard transaction={broken} />);

    expect(screen.getByText('SOL amount unavailable')).toBeOnTheScreen();
    expect(screen.getByText(/≈ unavailable/)).toBeOnTheScreen();
  });

  test('shows an invalid time as unavailable', async () => {
    await render(<TransactionCard transaction={{ ...receipt, block_time: 'yesterday' }} />);

    expect(screen.getByText('unavailable')).toBeOnTheScreen();
  });

  test('shows a kind added after this app version as unclassified', async () => {
    const unknownKind = { ...receipt, kind: 'stake' } as unknown as typeof receipt;
    await render(<TransactionCard transaction={unknownKind} />);

    expect(screen.getByText('Unclassified')).toBeOnTheScreen();
  });
});
