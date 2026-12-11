import { fireEvent, render, screen } from '@testing-library/react-native';

import { sampleWalletEvents } from '@/api/sample-data';
import { LedgerEntry } from '@/components/ledger-entry';
import { localDayAndMonth } from '@/lib/format';

const [swap, receipt, failed] = sampleWalletEvents('EPjFWdd5AufqSSqeM2qN1xzybapC8G4wEGGkZwyTDt1v').transactions;

test('shows both legs of a swap with their reference value and range', async () => {
  await render(<LedgerEntry transaction={swap} />);

  expect(screen.getByText('Swap')).toBeOnTheScreen();
  expect(screen.getByText(/1\.5 SOL/)).toBeOnTheScreen();
  expect(screen.getByText(/213\.02 USDC/)).toBeOnTheScreen();
  expect(screen.getAllByText('Reference')).toHaveLength(2);
  expect(screen.getByText(/\$212\.70–\$214\.35/)).toBeOnTheScreen();
});

test('shows the reason when there is no price, never a value', async () => {
  await render(<LedgerEntry transaction={receipt} />);

  expect(screen.getByText('No price')).toBeOnTheScreen();
  expect(screen.getByText('Asset not supported yet')).toBeOnTheScreen();
  expect(screen.queryByText(/≈/)).toBeNull();
});

test('marks a failed transaction that only paid the network fee', async () => {
  await render(<LedgerEntry transaction={failed} />);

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

    await render(<LedgerEntry transaction={broken} />);

    expect(screen.getByText('SOL amount unavailable')).toBeOnTheScreen();
    expect(screen.getByText(/≈ unavailable/)).toBeOnTheScreen();
  });

  test('shows an invalid time as unavailable', async () => {
    await render(<LedgerEntry transaction={{ ...receipt, block_time: 'yesterday' }} />);

    expect(screen.getByText('unavailable')).toBeOnTheScreen();
  });

  test('shows a kind added after this app version as unclassified', async () => {
    const unknownKind = { ...receipt, kind: 'stake' } as unknown as typeof receipt;
    await render(<LedgerEntry transaction={unknownKind} />);

    expect(screen.getByText('Unclassified')).toBeOnTheScreen();
  });
});

test('shows the local day and month in the date column', async () => {
  await render(<LedgerEntry transaction={swap} />);
  const date = localDayAndMonth(swap.block_time);

  expect(screen.getByText(date!.day)).toBeOnTheScreen();
  expect(screen.getByText(date!.month)).toBeOnTheScreen();
});

test('shows a dash in the date column when the network gave no time', async () => {
  await render(<LedgerEntry transaction={{ ...receipt, block_time: null }} />);

  expect(screen.getByText('–')).toBeOnTheScreen();
  expect(screen.getByText('Time unknown')).toBeOnTheScreen();
});

describe('explaining a value', () => {
  it('opens the proof of an event with its amount and price claim', async () => {
    const onExplain = jest.fn();
    await render(<LedgerEntry transaction={swap} onExplain={onExplain} />);

    await fireEvent.press(screen.getByLabelText('Why this number? −1.5 SOL'));

    expect(onExplain).toHaveBeenCalledWith({ title: '−1.5 SOL', claim: swap.events[0].price });
  });

  it('opens the reason of an event without a price', async () => {
    const onExplain = jest.fn();
    await render(<LedgerEntry transaction={receipt} onExplain={onExplain} />);

    await fireEvent.press(screen.getByLabelText(/Why this number\?/));

    expect(onExplain).toHaveBeenCalledWith(expect.objectContaining({ claim: receipt.events[0].price }));
  });

  it('opens the proof of the network fee', async () => {
    const onExplain = jest.fn();
    await render(<LedgerEntry transaction={swap} onExplain={onExplain} />);

    await fireEvent.press(screen.getByLabelText('Why this number? Network fee 0.000005 SOL'));

    expect(onExplain).toHaveBeenCalledWith({ title: 'Network fee 0.000005 SOL', claim: swap.fee?.price });
  });

  it('shows no tappable rows when nothing handles the tap', async () => {
    await render(<LedgerEntry transaction={swap} />);

    expect(screen.queryByLabelText(/Why this number\?/)).toBeNull();
  });
});
